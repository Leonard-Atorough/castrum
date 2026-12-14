package render

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/Leonard-Atorough/castrum/animation"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
	"github.com/Leonard-Atorough/castrum/visual"
)

const initialFrameCap = 16

// Collector collects the visuals of one world into reusable frame buffers.
// It is not safe for concurrent use.
type Collector struct {
	world        *core.World
	userCamera   *core.Query3[Camera, core.WorldTransform, core.PrevTransform]
	engineCamera *core.Query4[Camera, core.WorldTransform, core.PrevTransform, engineCamera]
	loader       *asset.Loader
	cache        derivedCache
	frame        Frame
	images       *core.Query3[sprite.Sprite, core.WorldTransform, core.PrevTransform]
	rectangles   *core.Query3[primitive.Rectangle, core.WorldTransform, core.PrevTransform]
	ellipses     *core.Query3[primitive.Ellipse, core.WorldTransform, core.PrevTransform]
	lines        *core.Query3[primitive.Line, core.WorldTransform, core.PrevTransform]
	texts        *core.Query4[text.Text, text.ComputedText, core.WorldTransform, core.PrevTransform]
	animators    *core.Query3[animation.Animator, core.WorldTransform, core.PrevTransform]
}

// NewCollector creates a collector bound to world.
func NewCollector(world *core.World) *Collector {
	hidden := func(s visual.Style) bool {
		return s.Hidden
	}
	userCamera, engineCamera := primaryCameraQueries(world)
	return &Collector{
		world:        world,
		userCamera:   userCamera,
		engineCamera: engineCamera,
		images: visibleQuery(world, func(s sprite.Sprite) bool {
			return !hidden(s.Style)
		}),
		rectangles: visibleQuery(world, func(p primitive.Rectangle) bool {
			return !hidden(p.Style)
		}),
		ellipses: visibleQuery(world, func(p primitive.Ellipse) bool {
			return !hidden(p.Style)
		}),
		lines: visibleQuery(world, func(p primitive.Line) bool {
			return !hidden(p.Style)
		}),
		texts: core.NewQuery4[text.Text, text.ComputedText, core.WorldTransform, core.PrevTransform](world).
			Where(func(_ core.Entity, x *text.Text, _ *text.ComputedText, _ *core.WorldTransform, _ *core.PrevTransform) bool {
				return !hidden(x.Style)
			}),
		animators: visibleQuery(world, func(a animation.Animator) bool {
			return !hidden(a.Style)
		}),
		cache: newDerivedCache(),
		frame: NewFrame(initialFrameCap),
	}
}

// Collect builds a frame of the world's visible visuals, interpolating
// transforms by alpha. Alpha is expected to be in [0, 1] and is not validated;
// 1 selects current transforms. The context must belong to the world passed
// to [NewCollector].
//
// The returned slices are borrowed until the next Collect call, including a
// call that returns an error. Colors and the camera are snapshots.
//
// Text is included only when it has a [text.ComputedText] layout. Run
// [text.TextLayoutSystem] after text edits and before collection. Collected
// text lines are copies of the layout. A missing primary camera returns an
// empty frame and an unframed camera. Asset loading requires a loader only
// when the frame needs an asset.
//
// Items are sorted by ascending layer, sort order, and world Y. Equal keys
// preserve collection order: sprites, rectangles, ellipses, lines, text, then
// animators.
//
// Collect returns an error if camera, resource, asset, or animation resolution
// fails. On error, the returned frame and camera are zero values.
func (c *Collector) Collect(ctx *core.Context, alpha float64) (Frame, Camera, error) {
	c.frame.Reset()
	c.loader = nil
	if ctx.World != c.world {
		return Frame{}, Camera{}, fmt.Errorf("castrum: render: Collector.Collect: context belongs to a different world")
	}
	win, err := ctx.World.Resource[Window]()
	if err != nil {
		return Frame{}, Camera{}, fmt.Errorf("castrum: render: Collector.Collect: resolve window: %w", err)
	}
	viewport := win.Viewport()
	camera, ok, err := c.foldCamera(alpha, viewport.LogicalWidth, viewport.LogicalHeight)
	if err != nil {
		return Frame{}, Camera{}, fmt.Errorf("castrum: render: Collector.Collect: resolve camera: %w", err)
	}
	if !ok {
		return Frame{}, Camera{}, nil
	}
	cullRect, _ := camera.VisibleRect()

	if err := c.collectImage(cullRect, alpha); err != nil {
		return Frame{}, Camera{}, err
	}
	c.collectShapes(cullRect, alpha)
	if err := c.collectText(cullRect, alpha); err != nil {
		return Frame{}, Camera{}, err
	}
	if err := c.collectAnimator(ctx, cullRect, alpha); err != nil {
		return Frame{}, Camera{}, err
	}

	slices.SortStableFunc(c.frame.Order, compareOrderKeys)
	return c.frame, camera, nil
}

func (c *Collector) collectImage(cull geom.Rect, alpha float64) error {
	for _, row := range c.images.Execute() {
		spr, tr, prev := *row.A, *row.B, *row.C
		if spr.Asset == "" {
			continue
		}
		t := interpolated(prev, tr, alpha)

		id, rect, size, err := c.resolveImageSource(spr.Asset, asset.FileSheet(spr.Asset), spr.Region)
		if err != nil {
			return fmt.Errorf("castrum: render: Collector.collectImage: collect: texture %q: %w", spr.Asset, err)
		}

		if !visible(t, size, cull) {
			continue
		}

		idx := len(c.frame.Textures)
		c.frame.Textures = append(c.frame.Textures, TextureItem{
			Transformation: t, Tint: textureTint(spr.Style.Color), Opacity: 1, Texture: id,
			Rect: rect, FlipH: spr.Style.FlipH, FlipV: spr.Style.FlipV, Blend: spr.Style.Blend,
			Filter: spr.Style.Filter,
		})
		c.frame.Order = append(c.frame.Order, OrderKey{
			Layer: spr.Style.Layer, SortOrder: spr.Style.SortOrder, WorldY: t.T.Y,
			Bucket: BucketTexture, Index: uint32(idx),
		})
	}
	return nil
}

func (c *Collector) collectText(cull geom.Rect, alpha float64) error {
	for _, row := range c.texts.Execute() {
		src, layout, tr, prev := *row.A, *row.B, *row.C, *row.D
		if src.Content == "" || len(layout.Lines) == 0 {
			continue
		}

		t := interpolated(prev, tr, alpha)
		if !visibleShape(t, layout.Bounds.Size(), layout.Bounds.Center(), 0, cull) {
			continue
		}

		idx := len(c.frame.Texts)
		c.frame.Texts = append(c.frame.Texts, TextItem{
			Transformation: t, Lines: slices.Clone(layout.Lines),
			Color: styleTint(src.Style.Color, color.White), Bounds: layout.Bounds,
			Size: src.Size, Font: src.ResolvedFont(), Blend: src.Style.Blend,
		})
		c.frame.Order = append(c.frame.Order, OrderKey{
			Layer: src.Style.Layer, SortOrder: src.Style.SortOrder, WorldY: t.T.Y,
			Bucket: BucketText, Index: uint32(idx),
		})
	}
	return nil
}

func (c *Collector) collectShapes(cull geom.Rect, alpha float64) {
	for _, row := range c.rectangles.Execute() {
		rect := *row.A
		t := interpolated(*row.C, *row.B, alpha)
		if !visibleShape(t, rect.Size, geom.Vector2{}, shapeExpand(rect.Style, false), cull) {
			continue
		}
		idx := len(c.frame.Rectangles)
		c.frame.Rectangles = append(c.frame.Rectangles, RectangleItem{
			Transformation: t, Size: rect.Size, Style: snapshotShapeStyle(rect.Style),
		})
		c.frame.Order = append(c.frame.Order, shapeOrder(rect.Style, t, BucketRectangle, idx))
	}
	for _, row := range c.ellipses.Execute() {
		ellipse := *row.A
		t := interpolated(*row.C, *row.B, alpha)
		size := geom.Vector2{X: 2 * ellipse.Radii.X, Y: 2 * ellipse.Radii.Y}
		if !visibleShape(t, size, geom.Vector2{}, shapeExpand(ellipse.Style, false), cull) {
			continue
		}
		idx := len(c.frame.Ellipses)
		c.frame.Ellipses = append(c.frame.Ellipses, EllipseItem{
			Transformation: t, Radii: ellipse.Radii, Style: snapshotShapeStyle(ellipse.Style),
		})
		c.frame.Order = append(c.frame.Order, shapeOrder(ellipse.Style, t, BucketEllipse, idx))
	}
	for _, row := range c.lines.Execute() {
		line := *row.A
		t := interpolated(*row.C, *row.B, alpha)
		bounds := geom.Segment{Start: line.From, End: line.To}.BoundingBox()
		if !visibleShape(t, bounds.Size(), bounds.Center(), shapeExpand(line.Style, true), cull) {
			continue
		}
		idx := len(c.frame.Lines)
		c.frame.Lines = append(c.frame.Lines, LineItem{
			Transformation: t, From: line.From, To: line.To, Style: snapshotShapeStyle(line.Style),
		})
		c.frame.Order = append(c.frame.Order, shapeOrder(line.Style, t, BucketLine, idx))
	}
}

func (c *Collector) collectAnimator(ctx *core.Context, cull geom.Rect, alpha float64) error {
	var sets animation.Sets
	if _, _, _, _, ok := c.animators.First(); ok && ctx.World.HasResource[animation.Sets]() {
		var err error
		sets, err = ctx.World.Resource[animation.Sets]()
		if err != nil {
			return fmt.Errorf("castrum: render: Collector.collectAnimator: collect: resolve animation sets: %w", err)
		}
	}
	for e, row := range c.animators.Execute() {
		anim, tr, prev := *row.A, *row.B, *row.C
		frames, err := anim.Frames(sets)
		if err != nil {
			return fmt.Errorf("castrum: render: Collector.collectAnimator: collect: animator: entity %d: %w", e.ID(), err)
		}

		t := interpolated(prev, tr, alpha)

		for _, f := range frames {
			style := anim.Style
			id, rect, size, err := c.resolveImageSource("", f.Source, f.Region)
			if err != nil {
				return fmt.Errorf("castrum: render: Collector.collectAnimator: collect: animator: entity %d: %w", e.ID(), err)
			}

			if !visible(t, size, cull) {
				continue
			}
			idx := len(c.frame.Textures)
			c.frame.Textures = append(c.frame.Textures, TextureItem{
				Transformation: t, Tint: textureTint(style.Color), Opacity: f.Weight, Texture: id, Rect: rect,
				FlipH: style.FlipH, FlipV: style.FlipV, Blend: style.Blend, Filter: style.Filter,
			})
			c.frame.Order = append(c.frame.Order, OrderKey{
				Layer: style.Layer, SortOrder: style.SortOrder, WorldY: t.T.Y,
				Bucket: BucketTexture, Index: uint32(idx),
			})
		}
	}
	return nil
}

func (c *Collector) resolveImageSource(id asset.ID, ref asset.SheetRef, region string) (asset.ID, image.Rectangle, geom.Vector2, error) {
	if err := c.resolveLoader(); err != nil {
		return "", image.Rectangle{}, geom.Vector2{}, err
	}
	key := regionKey{ref, region}
	if region != "" {
		if r, ok := c.cache.Regions[key]; ok {
			return r.texture, r.rect, geom.Vector2{X: float64(r.rect.Dx()), Y: float64(r.rect.Dy())}, nil
		}
	} else if size, ok := c.cache.Textures[id]; ok {
		return id, image.Rectangle{}, size, nil
	}

	if region != "" {
		resolved, err := ref.Resolve(c.loader)
		if err != nil {
			return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: sheet: %w", err)
		}
		rect, err := resolved.Region(region)
		if err != nil {
			return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: sheet region %q: %w", region, err)
		}
		texture, err := c.loadTexture(resolved.Texture)
		if err != nil {
			return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: sheet region %q: %w", region, err)
		}
		if texture.Image == nil {
			return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: sheet texture %q has no decoded image", resolved.Texture)
		}
		if !rect.In(texture.Image.Bounds()) {
			return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: sheet region %q falls outside texture %q bounds %v",
				region, resolved.Texture, texture.Image.Bounds())
		}
		if c.cache.cacheable {
			c.cache.Regions[key] = cachedRegion{resolved.Texture, rect}
		}
		return resolved.Texture, rect, geom.Vector2{X: float64(rect.Dx()), Y: float64(rect.Dy())}, nil
	}

	texture, err := c.loadTexture(id)
	if err != nil {
		return "", image.Rectangle{}, geom.Vector2{}, err
	}
	if texture.Image == nil {
		return "", image.Rectangle{}, geom.Vector2{}, fmt.Errorf("castrum: render: Collector.resolveImageSource: collect: texture %q has no decoded image", id)
	}
	size := geom.Vector2{X: float64(texture.Width), Y: float64(texture.Height)}
	if c.cache.cacheable {
		c.cache.Textures[id] = size
	}
	return id, image.Rectangle{}, size, nil
}

func (c *Collector) resolveLoader() error {
	if c.loader != nil {
		return nil
	}
	loader, err := c.world.Resource[*asset.Loader]()
	if err != nil {
		return fmt.Errorf("castrum: render: Collector.resolveLoader: collect: resolve asset loader: %w", err)
	}
	c.loader = loader
	c.cache.sync(loader)
	return nil
}

func textureTint(clr *color.RGBA) color.Color {
	if clr == nil {
		return nil
	}
	return *clr
}

func (c *Collector) loadTexture(id asset.ID) (asset.TextureData, error) {
	data, err := c.loader.Load[asset.TextureData](string(id))
	if err != nil {
		return asset.TextureData{}, fmt.Errorf("castrum: render: Collector.loadTexture: collect: load texture %q: %w", id, err)
	}

	return data, nil
}

func (c *Collector) foldCamera(alpha float64, width, height int) (Camera, bool, error) {
	entity, cam, transform, prev, ok := firstPrimary(c.userCamera, c.engineCamera)
	if !ok {
		return Camera{}, false, nil
	}
	framed, err := resolveFraming(cam, prev, transform, alpha, width, height)
	if err != nil {
		return Camera{}, false, err
	}
	if err := entity.SetComponent(c.world, framed); err != nil {
		return Camera{}, false, err
	}
	return framed, true, nil
}

func visibleQuery[C any](world *core.World, visible func(C) bool) *core.Query3[C, core.WorldTransform, core.PrevTransform] {
	return core.NewQuery3[C, core.WorldTransform, core.PrevTransform](world).
		Where(func(_ core.Entity, c *C, _ *core.WorldTransform, _ *core.PrevTransform) bool {
			return visible(*c)
		})
}

func shapeExpand(style visual.Style, line bool) float64 {
	if line || style.Outline {
		return style.StrokeWidth / 2
	}
	return 0
}

func snapshotShapeStyle(style visual.Style) ShapeStyle {
	clr := color.RGBA{A: 255}
	if style.Color != nil {
		clr = *style.Color
	}
	return ShapeStyle{
		Color: clr, Outline: style.Outline, StrokeWidth: style.StrokeWidth,
		Blend: style.Blend,
	}
}

func shapeOrder(style visual.Style, t geom.Transformation2D, bucket uint8, index int) OrderKey {
	return OrderKey{Layer: style.Layer, SortOrder: style.SortOrder, WorldY: t.T.Y, Bucket: bucket, Index: uint32(index)}
}

func interpolated(prev core.PrevTransform, tr core.WorldTransform, alpha float64) geom.Transformation2D {
	position, rotation, scale := geom.Transformation2D(tr).FromMatrix()
	return geom.NewTransformation2D(
		prev.Position.Lerp(position, alpha),
		prev.Rotation+(rotation-prev.Rotation)*alpha,
		prev.Scale.Lerp(scale, alpha),
	)
}

func visible(t geom.Transformation2D, size geom.Vector2, cull geom.Rect) bool {
	return mappedBounds(t, geom.RectFromCenterSize(geom.Vector2{}, size)).
		OverlapsOrTouches(cull)
}

func visibleShape(t geom.Transformation2D, size, offset geom.Vector2, expand float64, cull geom.Rect) bool {
	half := geom.Vector2{
		X: math.Abs(size.X)/2 + expand,
		Y: math.Abs(size.Y)/2 + expand,
	}
	return mappedBounds(t, geom.RectFromCenterSize(offset, half.Mul(2))).
		OverlapsOrTouches(cull)
}

func compareOrderKeys(a, b OrderKey) int {
	if a.Layer != b.Layer {
		return cmp.Compare(a.Layer, b.Layer)
	}
	if a.SortOrder != b.SortOrder {
		return cmp.Compare(a.SortOrder, b.SortOrder)
	}
	if a.WorldY != b.WorldY {
		return cmp.Compare(a.WorldY, b.WorldY)
	}
	return 0
}

func styleTint(clr *color.RGBA, fallback color.Color) color.Color {
	if clr == nil {
		return fallback
	}
	return *clr
}

type regionKey struct {
	Sheet  asset.SheetRef
	Region string
}

type cachedRegion struct {
	texture asset.ID
	rect    image.Rectangle
}

type derivedCache struct {
	loader    *asset.Loader
	epoch     uint64
	cacheable bool
	Textures  map[asset.ID]geom.Vector2
	Regions   map[regionKey]cachedRegion
}

func newDerivedCache() derivedCache {
	return derivedCache{
		Textures: map[asset.ID]geom.Vector2{},
		Regions:  map[regionKey]cachedRegion{},
	}
}

func (dc *derivedCache) sync(loader *asset.Loader) {
	if e := loader.Epoch(); loader != dc.loader || e != dc.epoch || loader.CachePolicy() == asset.CacheBypass {
		clear(dc.Textures)
		clear(dc.Regions)
		dc.epoch = e
	}
	dc.loader = loader
	dc.cacheable = loader.CachePolicy() != asset.CacheBypass
}

func mappedBounds(t geom.Transformation2D, r geom.Rect) geom.Rect {
	corners := [4]geom.Vector2{
		t.MapPoint(r.Min),
		t.MapPoint(geom.Vector2{X: r.Max.X, Y: r.Min.Y}),
		t.MapPoint(r.Max),
		t.MapPoint(geom.Vector2{X: r.Min.X, Y: r.Max.Y}),
	}
	return geom.RectFromPoints(corners[:]...)
}
