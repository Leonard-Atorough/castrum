package render

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Leonard-Atorough/castrum/animation"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/signal"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
	"github.com/Leonard-Atorough/castrum/visual"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

type collectorScene struct {
	t         *testing.T
	world     *core.World
	ctx       *core.Context
	collector *Collector
}

func newCollectorScene(t *testing.T, loader *asset.Loader) *collectorScene {
	t.Helper()
	w := core.NewWorld()
	if err := w.Provide(func(*core.World) (Window, error) {
		return NewStaticWindow(Viewport{LogicalWidth: 100, LogicalHeight: 100, WindowWidth: 100, WindowHeight: 100}), nil
	}); err != nil {
		t.Fatal(err)
	}
	if loader != nil {
		if err := w.InsertResource(loader); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.NewEntity(
		Camera{Primary: true},
		core.Transform{Scale: geom.Vector2{X: 1, Y: 1}},
		core.PrevTransform{Scale: geom.Vector2{X: 1, Y: 1}},
	); err != nil {
		t.Fatal(err)
	}
	return &collectorScene{t: t, world: w, ctx: &core.Context{World: w}, collector: NewCollector(w)}
}

func (s *collectorScene) add(visual any, transform core.Transform) core.Entity {
	s.t.Helper()
	return s.addWithPrevious(visual, transform, core.PrevTransform{
		Position: transform.Position, Rotation: transform.Rotation, Scale: transform.Scale,
	})
}

func (s *collectorScene) addWithPrevious(visual any, transform core.Transform, previous core.PrevTransform) core.Entity {
	s.t.Helper()
	entity, err := s.world.NewEntity(visual, transform, previous)
	if err != nil {
		s.t.Fatal(err)
	}
	return entity
}

func (s *collectorScene) collect(alpha float64) (Frame, Camera) {
	s.t.Helper()
	frame, camera, err := s.collector.Collect(s.ctx, alpha)
	if err != nil {
		s.t.Fatal(err)
	}
	return frame, camera
}

func (s *collectorScene) layoutText() {
	s.t.Helper()
	if err := text.TextLayoutSystem(s.ctx); err != nil {
		s.t.Fatal(err)
	}
}

func testTransform(x, y float64) core.Transform {
	return core.Transform{Position: geom.Vector2{X: x, Y: y}, Scale: geom.Vector2{X: 1, Y: 1}}
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func collectorFiles(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"tex.png":              {Data: testPNG(t, 4, 4)},
		"sheet.json":           {Data: []byte(`{"texture":"tex.png","regions":{"a":{"x":0,"y":0,"w":2,"h":2},"b":{"x":2,"y":2,"w":2,"h":2}}}`)},
		"oversized.json":       {Data: []byte(`{"texture":"tex.png","regions":{"a":{"x":0,"y":0,"w":99,"h":2}}}`)},
		"missing-texture.json": {Data: []byte(`{"texture":"missing.png","regions":{"a":{"x":0,"y":0,"w":2,"h":2}}}`)},
		"font.ttf":             {Data: goregular.TTF},
	}
}

func testLoader(t *testing.T, files fs.FS, policy asset.CachePolicy) *asset.Loader {
	t.Helper()
	loader, err := asset.NewLoader(files, asset.LoaderOptions{CachePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	return loader
}

func checkFrameOrder(t *testing.T, frame Frame) {
	t.Helper()
	seen := make(map[[2]uint32]bool)
	for _, key := range frame.Order {
		var count int
		switch key.Bucket {
		case BucketTexture:
			count = len(frame.Textures)
		case BucketText:
			count = len(frame.Texts)
		case BucketRectangle:
			count = len(frame.Rectangles)
		case BucketEllipse:
			count = len(frame.Ellipses)
		case BucketLine:
			count = len(frame.Lines)
		default:
			t.Fatalf("unknown bucket in order key %+v", key)
		}
		id := [2]uint32{uint32(key.Bucket), key.Index}
		if int(key.Index) >= count || seen[id] {
			t.Fatalf("invalid or duplicate order key %+v", key)
		}
		seen[id] = true
	}
	if len(seen) != len(frame.Textures)+len(frame.Texts)+len(frame.Rectangles)+len(frame.Ellipses)+len(frame.Lines) {
		t.Fatalf("order does not reference every item: %+v", frame)
	}
}

func testAnimator(t *testing.T) animation.Animator {
	t.Helper()
	animator, err := animation.NewAnimator("test", "play")
	if err != nil {
		t.Fatal(err)
	}
	return animator
}

func installAnimation(t *testing.T, s *collectorScene, sets map[string]animation.Set) {
	t.Helper()
	value, err := animation.NewSets(sets)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.world.InsertResource(value); err != nil {
		t.Fatal(err)
	}
	if err := s.world.Provide(func(*core.World) (*signal.Hub, error) { return signal.NewHub(), nil }); err != nil {
		t.Fatal(err)
	}
}

func animate(t *testing.T, s *collectorScene, tick uint64, dt time.Duration) {
	t.Helper()
	if err := animation.Animate(&core.Context{World: s.world, Tick: tick, DeltaTime: dt}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectOrder(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	track := func(region string) animation.Track {
		return animation.Track{Name: region, Source: "sheet.json", Frames: []string{region}, FPS: 1}
	}
	installAnimation(t, s, map[string]animation.Set{
		"test": {Name: "test", States: map[string]animation.State{
			"play": {Name: "play", Loop: animation.Loop, Tracks: []animation.Track{track("a"), track("b")}},
		}},
	})
	s.add(sprite.Sprite{Asset: "tex.png"}, testTransform(0, 0))
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}}, testTransform(0, 0))
	s.add(primitive.Ellipse{Radii: geom.Vector2{X: 1, Y: 1}}, testTransform(0, 0))
	s.add(primitive.Line{To: geom.Vector2{X: 1}}, testTransform(0, 0))
	s.add(text.Text{Font: "font.ttf", Content: "tie", Size: 12}, testTransform(0, 0))
	s.add(testAnimator(t), testTransform(0, 0))
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2},
		Style: sprite.Style{Layer: 1, SortOrder: -1}}, testTransform(0, -10))
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2},
		Style: sprite.Style{SortOrder: -1}}, testTransform(0, 10))
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}}, testTransform(0, -1))
	animate(t, s, 1, time.Millisecond)
	s.layoutText()

	frame, _ := s.collect(1)
	checkFrameOrder(t, frame)
	want := []OrderKey{
		{SortOrder: -1, WorldY: 10, Bucket: BucketRectangle},
		{WorldY: -1, Bucket: BucketRectangle},
		{Bucket: BucketTexture, Index: 0},
		{Bucket: BucketRectangle, Index: 0},
		{Bucket: BucketEllipse, Index: 0},
		{Bucket: BucketLine, Index: 0},
		{Bucket: BucketText, Index: 0},
		{Bucket: BucketTexture},
		{Bucket: BucketTexture},
		{Layer: 1, SortOrder: -1, WorldY: -10, Bucket: BucketRectangle},
	}
	if len(frame.Order) != len(want) {
		t.Fatalf("order = %+v, want %+v", frame.Order, want)
	}
	for i := range want {
		key := frame.Order[i]
		key.Index = 0
		if key != want[i] {
			t.Errorf("order[%d] = %+v, want %+v", i, frame.Order[i], want[i])
		}
	}
	if frame.Textures[frame.Order[7].Index].Rect != image.Rect(0, 0, 2, 2) ||
		frame.Textures[frame.Order[8].Index].Rect != image.Rect(2, 2, 4, 4) {
		t.Errorf("animation track order = %+v", frame.Textures)
	}
}

func TestCollectTextureAndSheet(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	tint := color.RGBA{R: 60, G: 30, B: 10, A: 128}
	s.add(sprite.Sprite{Asset: "tex.png"}, testTransform(-10, 0))
	s.add(sprite.Sprite{Asset: "sheet.json", Region: "b", Style: sprite.Style{
		Color: &tint, FlipH: true, FlipV: true,
	}}, testTransform(10, 1))
	frame, _ := s.collect(1)
	if len(frame.Textures) != 2 {
		t.Fatalf("textures = %+v", frame.Textures)
	}
	whole, region := frame.Textures[frame.Order[0].Index], frame.Textures[frame.Order[1].Index]
	if whole.Texture != "tex.png" || whole.Rect != (image.Rectangle{}) || whole.Tint != nil || whole.Opacity != 1 || whole.FlipH || whole.FlipV {
		t.Errorf("whole texture = %+v", whole)
	}
	tint.R = 1
	if region.Texture != "tex.png" || region.Rect != image.Rect(2, 2, 4, 4) ||
		region.Tint != (color.RGBA{R: 60, G: 30, B: 10, A: 128}) || region.Opacity != 1 || !region.FlipH || !region.FlipV {
		t.Errorf("sheet region = %+v", region)
	}
}

func TestCollectText(t *testing.T) {
	loader := testLoader(t, collectorFiles(t), asset.CacheReuse)
	s := newCollectorScene(t, loader)
	tint := color.RGBA{R: 20, G: 30, B: 40, A: 128}
	s.add(text.Text{Font: "font.ttf", Content: "hello", Size: 12.5}, testTransform(-10, 0))
	s.add(text.Text{Font: "font.ttf", Content: "world", Size: 13.25, Style: sprite.Style{Color: &tint}}, testTransform(10, 1))
	s.layoutText()
	frame, _ := s.collect(1)
	if len(frame.Texts) != 2 {
		t.Fatalf("texts = %+v", frame.Texts)
	}
	font, err := loader.Load[asset.FontData]("font.ttf")
	if err != nil {
		t.Fatal(err)
	}
	width, height := font.Measure(12.5, "hello")
	if got := frame.Texts[frame.Order[0].Index]; got.Font != "font.ttf" || len(got.Lines) != 1 || got.Lines[0].Text != "hello" || got.Size != 12.5 ||
		got.Bounds.Size() != (geom.Vector2{X: width, Y: height}) || width <= 0 || height <= 0 || got.Color != color.White {
		t.Errorf("default text = %+v; measured bounds %v x %v", got, width, height)
	}
	tint.R = 1
	if got := frame.Texts[frame.Order[1].Index]; got.Size != 13.25 || got.Color != (color.RGBA{R: 20, G: 30, B: 40, A: 128}) {
		t.Errorf("tinted text = %+v", got)
	}
}

func TestCollectTextDefaultFont(t *testing.T) {
	loader := testLoader(t, builtin.WithFilesystem(collectorFiles(t)), asset.CacheReuse)
	s := newCollectorScene(t, loader)
	entity := s.add(text.Text{Content: "hello", Size: 12}, testTransform(0, 0))
	s.layoutText()
	frame, _ := s.collect(1)
	if len(frame.Texts) != 1 || frame.Texts[0].Font != builtin.Font || len(frame.Texts[0].Lines) != 1 || frame.Texts[0].Lines[0].Text != "hello" {
		t.Fatalf("default font text = %+v", frame.Texts)
	}
	src, ok := entity.Component[text.Text](s.world)
	if !ok || src.Font != "" {
		t.Fatalf("collection changed authored font: %+v", src)
	}
}

func TestCollectMultilineText(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	src := text.Text{
		Font: "font.ttf", Size: 20, Content: "wide\ni",
		TextLayout: text.TextLayout{Align: text.AlignRight, AnchorX: text.AnchorXLeft, AnchorY: text.AnchorYTop, LineSpacing: 4},
	}
	entity := s.add(src, testTransform(0, 0))
	frame, _ := s.collect(1)
	if len(frame.Texts) != 0 {
		t.Fatal("text without a computed layout was collected")
	}
	s.layoutText()
	computed, ok := entity.Component[text.ComputedText](s.world)
	if !ok {
		t.Fatal("computed text missing")
	}
	frame, _ = s.collect(1)
	if len(frame.Texts) != 1 || frame.Texts[0].Bounds != computed.Bounds ||
		!slices.Equal(frame.Texts[0].Lines, computed.Lines) {
		t.Fatalf("collected text = %+v, layout = %+v", frame.Texts, computed)
	}
	frame.Texts[0].Lines[0].Text = "modified"
	computed, _ = entity.Component[text.ComputedText](s.world)
	if computed.Lines[0].Text != "wide" {
		t.Fatal("frame lines alias the computed component")
	}
}

func TestCollectTextAnchoredCulling(t *testing.T) {
	for _, tc := range []struct {
		name      string
		bounds    geom.Rect
		transform core.Transform
		visible   bool
	}{
		{"right anchor overlaps", geom.Rect{Min: geom.Vector2{X: -30}, Max: geom.Vector2{Y: 10}}, testTransform(68, 0), true},
		{"left anchor outside", geom.Rect{Max: geom.Vector2{X: 30, Y: 10}}, testTransform(60, 0), false},
		{"mirrored anchor overlaps", geom.Rect{Max: geom.Vector2{X: 30, Y: 10}},
			core.Transform{Position: geom.Vector2{X: 68}, Scale: geom.Vector2{X: -1, Y: 1}}, true},
		{"rotated anchor overlaps", geom.Rect{Max: geom.Vector2{X: 30, Y: 10}},
			core.Transform{Position: geom.Vector2{Y: -68}, Scale: geom.Vector2{X: 1, Y: 1}, Rotation: math.Pi / 2}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newCollectorScene(t, nil)
			_, err := s.world.NewEntity(
				text.Text{Content: "text", Size: 12},
				text.ComputedText{Bounds: tc.bounds, Lines: []text.TextLine{{Text: "text"}}},
				tc.transform,
			)
			if err != nil {
				t.Fatal(err)
			}
			frame, _ := s.collect(1)
			if got := len(frame.Texts) != 0; got != tc.visible {
				t.Fatalf("visible = %v, want %v", got, tc.visible)
			}
		})
	}
}

func TestCollectShapes(t *testing.T) {
	s := newCollectorScene(t, nil)
	tint := color.RGBA{R: 20, G: 40, B: 60, A: 128}
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 4, Y: 8}, Style: sprite.Style{
		Blend: visual.BlendAdditive,
	}}, testTransform(0, 0))
	s.add(primitive.Ellipse{Radii: geom.Vector2{X: 3, Y: 5}, Style: sprite.Style{
		Color: &tint, Outline: true, StrokeWidth: 2, Blend: visual.BlendScreen,
	}}, testTransform(0, 1))
	s.add(primitive.Line{From: geom.Vector2{X: -20}, To: geom.Vector2{X: -10},
		Style: sprite.Style{StrokeWidth: 4, Blend: visual.BlendNormal}}, testTransform(62, 2))
	frame, _ := s.collect(1)
	if len(frame.Rectangles) != 1 || len(frame.Ellipses) != 1 || len(frame.Lines) != 1 {
		t.Fatalf("shapes = %+v", frame)
	}
	if got := frame.Rectangles[frame.Order[0].Index]; got.Size != (geom.Vector2{X: 4, Y: 8}) ||
		got.Style.Color != (color.RGBA{A: 255}) || got.Style.Outline || got.Style.Blend != visual.BlendAdditive {
		t.Errorf("rectangle = %+v", got)
	}
	tint.R = 1
	if got := frame.Ellipses[frame.Order[1].Index]; got.Radii != (geom.Vector2{X: 3, Y: 5}) ||
		got.Style.Color != (color.RGBA{R: 20, G: 40, B: 60, A: 128}) || !got.Style.Outline ||
		got.Style.StrokeWidth != 2 || got.Style.Blend != visual.BlendScreen {
		t.Errorf("circle = %+v", got)
	}
	if got := frame.Lines[frame.Order[2].Index]; got.From != (geom.Vector2{X: -20}) ||
		got.To != (geom.Vector2{X: -10}) || got.Style.StrokeWidth != 4 || got.Style.Blend != visual.BlendNormal {
		t.Errorf("offset line = %+v", got)
	}
}

func TestCollectMultipleShapeComponents(t *testing.T) {
	s := newCollectorScene(t, nil)
	if _, err := s.world.NewEntity(
		primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}},
		primitive.Ellipse{Radii: geom.Vector2{X: 1, Y: 1}},
		primitive.Line{To: geom.Vector2{X: 1}},
		testTransform(0, 0), core.PrevTransform{Scale: geom.Vector2{X: 1, Y: 1}},
	); err != nil {
		t.Fatal(err)
	}
	frame, _ := s.collect(1)
	checkFrameOrder(t, frame)
	if len(frame.Rectangles) != 1 || len(frame.Ellipses) != 1 || len(frame.Lines) != 1 {
		t.Fatalf("multiple shapes = %+v", frame)
	}
}

func TestCollectHiddenAndEmpty(t *testing.T) {
	s := newCollectorScene(t, nil)
	s.add(sprite.Sprite{}, testTransform(0, 0))
	s.add(sprite.Sprite{Asset: "missing.png", Style: sprite.Style{Hidden: true}}, testTransform(0, 0))
	s.add(text.Text{Font: "missing.ttf", Size: 12}, testTransform(0, 0))
	s.add(text.Text{Font: "missing.ttf", Content: "hidden", Size: 12, Style: sprite.Style{Hidden: true}}, testTransform(0, 0))
	s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}, Style: sprite.Style{Hidden: true}}, testTransform(0, 0))
	s.add(primitive.Ellipse{Radii: geom.Vector2{X: 1, Y: 1}, Style: sprite.Style{Hidden: true}}, testTransform(0, 0))
	s.add(primitive.Line{To: geom.Vector2{X: 1}, Style: sprite.Style{Hidden: true}}, testTransform(0, 0))
	animator := testAnimator(t)
	animator.Style.Hidden = true
	s.add(animator, testTransform(0, 0))
	frame, _ := s.collect(1)
	if len(frame.Order) != 0 {
		t.Fatalf("hidden or empty visuals emitted: %+v", frame)
	}
}

func TestCollectInterpolation(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	s.addWithPrevious(sprite.Sprite{Asset: "tex.png"},
		core.Transform{Position: geom.Vector2{X: 10, Y: 6}, Scale: geom.Vector2{X: 3, Y: 2}, Rotation: 1},
		core.PrevTransform{Position: geom.Vector2{X: -10, Y: 2}, Scale: geom.Vector2{X: 1, Y: 4}, Rotation: -1})
	frame, _ := s.collect(0.5)
	want := geom.NewTransformation2D(geom.Vector2{Y: 4}, 0, geom.Vector2{X: 2, Y: 3})
	if len(frame.Textures) != 1 || frame.Textures[0].Transformation != want || frame.Order[0].WorldY != 4 {
		t.Fatalf("interpolated frame = %+v, want transform %+v", frame, want)
	}
}

func TestCollectCameraSnapshot(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	cameraEntity, _, ok := core.NewQuery1[Camera](s.world).First()
	if !ok {
		t.Fatal("camera missing")
	}
	if err := cameraEntity.SetComponent(s.world, core.Transform{Position: geom.Vector2{X: 10}, Scale: geom.Vector2{X: 1, Y: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := core.UpdateGlobalTransformSystem()(s.ctx); err != nil {
		t.Fatal(err)
	}
	s.add(sprite.Sprite{Asset: "tex.png"}, testTransform(56, 0))
	frame, camera := s.collect(0.5)
	if !camera.Framed() || len(frame.Textures) != 1 {
		t.Fatalf("interpolated camera or culling: frame %+v, camera %+v", frame, camera)
	}
	if pos, ok := camera.Position(); !ok || pos != (geom.Vector2{X: 5}) {
		t.Fatalf("camera position = %v, framed = %v", pos, ok)
	}
	s.collect(1)
	if pos, _ := camera.Position(); pos != (geom.Vector2{X: 5}) {
		t.Fatalf("camera snapshot changed: %v", pos)
	}
}

func TestCollectTextureCulling(t *testing.T) {
	for _, tc := range []struct {
		name        string
		x, rotation float64
		scale       geom.Vector2
		visible     bool
	}{
		{"touching", 52, 0, geom.Vector2{X: 1, Y: 1}, true},
		{"outside", 52.1, 0, geom.Vector2{X: 1, Y: 1}, false},
		{"negative scale", 52, 0, geom.Vector2{X: -1, Y: 1}, true},
		{"rotation", 52.5, math.Pi / 4, geom.Vector2{X: 1, Y: 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
			s.add(sprite.Sprite{Asset: "tex.png"}, core.Transform{Position: geom.Vector2{X: tc.x}, Scale: tc.scale, Rotation: tc.rotation})
			frame, _ := s.collect(1)
			if got := len(frame.Textures) == 1; got != tc.visible {
				t.Fatalf("visible = %v, want %v", got, tc.visible)
			}
		})
	}
}

func TestCollectShapeCulling(t *testing.T) {
	for _, tc := range []struct {
		name      string
		shape     primitive.Rectangle
		transform core.Transform
		visible   bool
	}{
		{"scaled rectangle", primitive.Rectangle{Size: geom.Vector2{X: 40, Y: 10}},
			core.Transform{Position: geom.Vector2{X: 58}, Scale: geom.Vector2{X: 0.5, Y: 1}}, true},
		{"outline touching", primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}, Style: sprite.Style{Outline: true, StrokeWidth: 4}},
			testTransform(53, 0), true},
		{"outline outside", primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}, Style: sprite.Style{Outline: true, StrokeWidth: 4}},
			testTransform(53.1, 0), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newCollectorScene(t, nil)
			s.add(tc.shape, tc.transform)
			frame, _ := s.collect(1)
			if got := len(frame.Rectangles) == 1; got != tc.visible {
				t.Fatalf("visible = %v, want %v", got, tc.visible)
			}
		})
	}
}

func TestCollectResourcesAndRecovery(t *testing.T) {
	t.Run("missing window", func(t *testing.T) {
		w := core.NewWorld()
		frame, camera, err := NewCollector(w).Collect(&core.Context{World: w}, 1)
		if err == nil || !strings.Contains(err.Error(), "window") || len(frame.Order) != 0 || camera.Framed() {
			t.Fatalf("frame %+v, camera %+v, error %v", frame, camera, err)
		}
	})
	t.Run("missing camera", func(t *testing.T) {
		s := newCollectorScene(t, nil)
		cameraEntity, _, ok := core.NewQuery1[Camera](s.world).First()
		if !ok {
			t.Fatal("camera missing")
		}
		if err := s.world.DestroyEntity(cameraEntity); err != nil {
			t.Fatal(err)
		}
		s.add(sprite.Sprite{Asset: "missing.png"}, testTransform(0, 0))
		frame, camera := s.collect(1)
		if len(frame.Order) != 0 || camera.Framed() {
			t.Fatalf("frame %+v, camera %+v", frame, camera)
		}
	})
	t.Run("missing loader", func(t *testing.T) {
		s := newCollectorScene(t, nil)
		s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}}, testTransform(0, 0))
		frame, _ := s.collect(1)
		if len(frame.Rectangles) != 1 {
			t.Fatalf("loaderless shape = %+v", frame)
		}
		s.add(sprite.Sprite{Asset: "tex.png"}, testTransform(0, 0))
		frame, camera, err := s.collector.Collect(s.ctx, 1)
		if err == nil || !strings.Contains(err.Error(), "loader") || len(frame.Order) != 0 || camera.Framed() {
			t.Fatalf("frame %+v, camera %+v, error %v", frame, camera, err)
		}
	})
	t.Run("failure, recovery and removal", func(t *testing.T) {
		s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
		s.add(primitive.Rectangle{Size: geom.Vector2{X: 2, Y: 2}}, testTransform(0, 0))
		tx := s.add(text.Text{Font: "missing.ttf", Content: "hello", Size: 12}, testTransform(0, 0))
		s.layoutText()
		frame, _ := s.collect(1)
		if len(frame.Rectangles) != 1 || len(frame.Texts) != 0 {
			t.Fatalf("failed layout frame = %+v", frame)
		}
		if err := tx.SetComponent(s.world, text.Text{Font: "font.ttf", Content: "hello", Size: 12}); err != nil {
			t.Fatal(err)
		}
		s.layoutText()
		frame, _ = s.collect(1)
		if len(frame.Rectangles) != 1 || len(frame.Texts) != 1 {
			t.Fatalf("recovered frame = %+v", frame)
		}
		if err := s.world.DestroyEntity(tx); err != nil {
			t.Fatal(err)
		}
		frame, _ = s.collect(1)
		if len(frame.Rectangles) != 1 || len(frame.Texts) != 0 {
			t.Fatalf("removed text remains: %+v", frame)
		}
	})
	t.Run("wrong world", func(t *testing.T) {
		s := newCollectorScene(t, nil)
		frame, camera, err := s.collector.Collect(&core.Context{World: core.NewWorld()}, 1)
		if err == nil || !strings.Contains(err.Error(), "different world") || len(frame.Order) != 0 || camera.Framed() {
			t.Fatalf("frame %+v, camera %+v, error %v", frame, camera, err)
		}
		s.collect(1)
	})
}

func TestCollectSheetErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sprite  sprite.Sprite
		context string
		missing bool
	}{
		{"missing sheet", sprite.Sprite{Asset: "missing.json", Region: "a"}, "missing.json", true},
		{"missing region", sprite.Sprite{Asset: "sheet.json", Region: "missing"}, "missing", false},
		{"outside region", sprite.Sprite{Asset: "oversized.json", Region: "a"}, "outside", false},
		{"missing texture", sprite.Sprite{Asset: "missing-texture.json", Region: "a"}, "missing.png", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
			s.add(tc.sprite, testTransform(0, 0))
			frame, camera, err := s.collector.Collect(s.ctx, 1)
			if err == nil || !strings.Contains(err.Error(), tc.context) || (tc.missing && !errors.Is(err, fs.ErrNotExist)) ||
				len(frame.Order) != 0 || camera.Framed() {
				t.Fatalf("frame %+v, camera %+v, error %v", frame, camera, err)
			}
		})
	}
}

func TestCollectCacheInvalidation(t *testing.T) {
	for _, policy := range []asset.CachePolicy{asset.CacheReuse, asset.CacheBypass} {
		name := "reuse"
		if policy == asset.CacheBypass {
			name = "bypass"
		}
		t.Run(name, func(t *testing.T) {
			smallSheet := `{"texture":"test.png","regions":{"a":{"x":0,"y":0,"w":2,"h":2}}}`
			largeSheet := `{"texture":"test.png","regions":{"a":{"x":0,"y":0,"w":20,"h":2}}}`
			files := fstest.MapFS{
				"test.png":  {Data: testPNG(t, 4, 4)},
				"test.json": {Data: []byte(smallSheet)},
			}
			loader := testLoader(t, files, policy)
			s := newCollectorScene(t, loader)
			s.add(sprite.Sprite{Asset: "test.png"}, testTransform(55, 0))
			s.add(sprite.Sprite{Asset: "test.json", Region: "a"}, testTransform(55, 0))
			frame, _ := s.collect(1)
			if len(frame.Order) != 0 {
				t.Fatalf("small assets visible: %+v", frame)
			}
			files["test.png"].Data = testPNG(t, 20, 4)
			files["test.json"].Data = []byte(largeSheet)
			if policy == asset.CacheReuse {
				loader.InvalidatePath("test.png")
				loader.InvalidatePath("test.json")
			}
			frame, _ = s.collect(1)
			if len(frame.Textures) != 2 || frame.Textures[0].Rect != (image.Rectangle{}) ||
				frame.Textures[1].Rect != image.Rect(0, 0, 20, 2) {
				t.Fatalf("updated assets culled or wrong region: %+v", frame.Textures)
			}
			replacement := testLoader(t, fstest.MapFS{
				"test.png":  {Data: testPNG(t, 4, 4)},
				"test.json": {Data: []byte(smallSheet)},
			}, asset.CacheReuse)
			if err := s.world.ReplaceResource(replacement); err != nil {
				t.Fatal(err)
			}
			frame, _ = s.collect(1)
			if len(frame.Textures) != 0 {
				t.Fatalf("replacement loader reused stale sizes: %+v", frame)
			}
		})
	}
}

func TestCollectTextInvalidation(t *testing.T) {
	files := collectorFiles(t)
	loader := testLoader(t, files, asset.CacheReuse)
	s := newCollectorScene(t, loader)
	s.add(text.Text{Font: "font.ttf", Content: "wide text", Size: 20}, testTransform(0, 0))
	s.layoutText()
	frame, _ := s.collect(1)
	if len(frame.Texts) != 1 {
		t.Fatalf("initial text = %+v", frame)
	}
	oldBounds := frame.Texts[0].Bounds
	files["font.ttf"].Data = gobold.TTF
	loader.InvalidatePath("font.ttf")
	s.layoutText()
	frame, _ = s.collect(1)
	if len(frame.Texts) != 1 {
		t.Fatalf("updated text = %+v", frame)
	}
	font, err := loader.Load[asset.FontData]("font.ttf")
	if err != nil {
		t.Fatal(err)
	}
	width, height := font.Measure(20, "wide text")
	if got := frame.Texts[0].Bounds; got == oldBounds || got.Size() != (geom.Vector2{X: width, Y: height}) {
		t.Fatalf("updated bounds = %v, old bounds = %v, want (%v, %v)", got, oldBounds, width, height)
	}
}

func TestCollectAnimationBlend(t *testing.T) {
	s := newCollectorScene(t, testLoader(t, collectorFiles(t), asset.CacheReuse))
	track := func(region string) []animation.Track {
		return []animation.Track{{Name: "body", Source: "sheet.json", Frames: []string{region}, FPS: 1}}
	}
	installAnimation(t, s, map[string]animation.Set{
		"test": {Name: "test", States: map[string]animation.State{
			"play": {Name: "play", Loop: animation.Loop, Tracks: track("a")},
			"next": {Name: "next", Loop: animation.Loop, Tracks: track("b"), EnterBlend: 1},
		}},
	})
	animator := testAnimator(t)
	animator.Style.Color = &color.RGBA{R: 128, G: 64, B: 32, A: 128}
	entity := s.add(animator, testTransform(0, 0))
	animate(t, s, 1, time.Millisecond)
	animator, ok := entity.Component[animation.Animator](s.world)
	if !ok {
		t.Fatal("animator missing")
	}
	animator.State = "next"
	if err := entity.SetComponent(s.world, animator); err != nil {
		t.Fatal(err)
	}
	animate(t, s, 2, 0)
	animate(t, s, 3, 500*time.Millisecond)
	frame, _ := s.collect(1)
	if len(frame.Textures) != 2 || frame.Textures[0].Rect != image.Rect(0, 0, 2, 2) || frame.Textures[1].Rect != image.Rect(2, 2, 4, 4) {
		t.Fatalf("blend layers = %+v", frame.Textures)
	}
	for _, item := range frame.Textures {
		if item.Texture != "tex.png" || item.Tint != (color.RGBA{R: 128, G: 64, B: 32, A: 128}) || item.Opacity != 0.5 {
			t.Errorf("blend item = %+v", item)
		}
	}
	started, ok := entity.Component[animation.Animator](s.world)
	if !ok {
		t.Fatal("animator missing")
	}
	other := newCollectorScene(t, nil)
	other.add(started, testTransform(0, 0))
	if _, _, err := other.collector.Collect(other.ctx, 1); err == nil || !strings.Contains(err.Error(), "unknown set") {
		t.Fatalf("missing animation set error = %v", err)
	}
}

func FuzzCollectorCulling(f *testing.F) {
	f.Add(int8(58), int8(0), int8(1), int8(4), int8(0))
	f.Add(int8(55), int8(45), int8(-3), int8(2), int8(90))
	f.Fuzz(func(t *testing.T, x, y, sx, sy, angle int8) {
		if sx == 0 || sy == 0 {
			return
		}
		scale := geom.Vector2{X: float64(sx) / 4, Y: float64(sy) / 4}
		rotation := float64(angle) * math.Pi / 180
		s := newCollectorScene(t, nil)
		s.add(primitive.Rectangle{Size: geom.Vector2{X: 20, Y: 10}},
			core.Transform{Position: geom.Vector2{X: float64(x), Y: float64(y)}, Scale: scale, Rotation: rotation})
		frame, _ := s.collect(1)

		sin, cos := math.Sincos(rotation)
		intersects := true
		for _, axis := range []geom.Vector2{{X: 1}, {Y: 1}, {X: cos, Y: sin}, {X: -sin, Y: cos}} {
			distance := math.Abs(float64(x)*axis.X + float64(y)*axis.Y)
			cameraRadius := 50 * (math.Abs(axis.X) + math.Abs(axis.Y))
			shapeRadius := 10*math.Abs(scale.X)*math.Abs(axis.X*cos+axis.Y*sin) +
				5*math.Abs(scale.Y)*math.Abs(-axis.X*sin+axis.Y*cos)
			if distance >= cameraRadius+shapeRadius-1e-9 {
				intersects = false
				break
			}
		}
		if intersects && len(frame.Rectangles) != 1 {
			t.Fatalf("intersecting rectangle was culled: position (%d, %d), scale %v, rotation %v", x, y, scale, rotation)
		}
	})
}
