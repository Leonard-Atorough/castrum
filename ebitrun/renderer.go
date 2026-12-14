package ebitrun

import (
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/visual"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type ScreenTarget struct {
	Image *ebiten.Image
}

func (t ScreenTarget) LogicalSize() (int, int) {
	b := t.Image.Bounds()
	return b.Dx(), b.Dy()
}

// guarantees EngineRenderer implements render.Renderer
var _ render.Renderer = (*EngineRenderer)(nil)

type EngineRenderer struct {
	textures *TextureProvider
	fonts    *FontProvider
}

func newEngineRenderer(textures *TextureProvider, fonts *FontProvider) *EngineRenderer {
	return &EngineRenderer{textures: textures, fonts: fonts}
}

func (r *EngineRenderer) Render(frame *render.Frame, camera render.Camera, target render.Target) error {
	screen, ok := target.(ScreenTarget)
	if !ok {
		return fmt.Errorf("castrum: ebitrun: EngineRenderer.Render: target is %T, want ScreenTarget", target)
	}

	view, ok := camera.ViewMatrix()
	if !ok {
		return errors.New("castrum: ebitrun: EngineRenderer.Render: without a framed camera")
	}
	zoom, _ := camera.Zoom()

	var errs []error
	for _, key := range frame.Order {
		var err error
		switch key.Bucket {
		case render.BucketTexture:
			err = r.drawTexture(screen.Image, view, frame.Textures[key.Index])
		case render.BucketText:
			err = r.drawText(screen.Image, view, frame.Texts[key.Index])
		case render.BucketRectangle:
			item := frame.Rectangles[key.Index]
			transform := item.Transformation.Concat(view)
			path := rectangleScreenPath(item.Size, transform)
			err = fillOrStroke(screen.Image, &path, item.Style.Color, item.Style.Outline,
				item.Style.StrokeWidth*zoom, item.Style.Blend)
		case render.BucketEllipse:
			item := frame.Ellipses[key.Index]
			transform := item.Transformation.Concat(view)
			path := ellipseScreenPath(item.Radii, transform)
			err = fillOrStroke(screen.Image, &path, item.Style.Color, item.Style.Outline,
				item.Style.StrokeWidth*zoom, item.Style.Blend)
		case render.BucketLine:
			item := frame.Lines[key.Index]
			transform := item.Transformation.Concat(view)
			from, to := transform.MapPoint(item.From), transform.MapPoint(item.To)
			path := lineScreenPath(from, to)
			err = fillOrStroke(screen.Image, &path, item.Style.Color, true,
				item.Style.StrokeWidth*zoom, item.Style.Blend)
		default:
			err = fmt.Errorf("castrum: ebitrun: EngineRenderer.Render: unknown bucket %d", key.Bucket)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (r *EngineRenderer) drawTexture(target *ebiten.Image, view geom.Transformation2D, item render.TextureItem) error {
	if math.IsNaN(item.Opacity) || item.Opacity < 0 || item.Opacity > 1 {
		return fmt.Errorf("castrum: ebitrun: EngineRenderer.drawTexture: render: texture %q opacity %v is outside [0, 1]", item.Texture, item.Opacity)
	}
	blend, err := mapBlend(item.Blend)
	if err != nil {
		return fmt.Errorf("castrum: ebitrun: EngineRenderer.drawTexture: render: texture %q blend: %w", item.Texture, err)
	}
	var img *ebiten.Image
	var w, h float64
	if item.Rect.Empty() {
		img, err = r.textures.Texture(item.Texture)
		if err != nil {
			return err
		}
		b := img.Bounds()
		w, h = float64(b.Dx()), float64(b.Dy())
	} else {
		img, err = r.textures.SubImageRect(item.Texture, item.Rect)
		if err != nil {
			return err
		}
		w = float64(item.Rect.Dx())
		h = float64(item.Rect.Dy())
	}
	if img == nil {
		return fmt.Errorf("castrum: ebitrun: EngineRenderer.drawTexture: render: texture %q unavailable", item.Texture)
	}

	// model: image-local → world. Flips mirror the axes around the center.
	model := item.Transformation
	if item.FlipH {
		model.A = model.A.Neg()
	}
	if item.FlipV {
		model.B = model.B.Neg()
	}
	// center: image anchored at center, not upper-left; then view: → pixels.
	center := pureTranslation(geom.Vector2{X: -w / 2, Y: -h / 2})
	screen := center.Concat(model).Concat(view)

	op := &ebiten.DrawImageOptions{
		GeoM: GeoM(screen), ColorScale: textureColorScale(item), Blend: blend,
		Filter: ebiten.Filter(item.Filter),
	}
	target.DrawImage(img, op)
	return nil
}

func (r *EngineRenderer) drawText(target *ebiten.Image, view geom.Transformation2D, item render.TextItem) error {
	face, err := r.fonts.Face(item.Font, item.Size)
	if err != nil {
		return err
	}
	blend, err := mapBlend(item.Blend)
	if err != nil {
		return fmt.Errorf("castrum: ebitrun: EngineRenderer.drawText: render:blend: %w", err)
	}

	model := item.Transformation
	for _, line := range item.Lines {
		screen := pureTranslation(line.Offset).Concat(model).Concat(view)
		op := &text.DrawOptions{GeoM: GeoM(screen), Blend: blend}
		op.ColorScale.ScaleWithColor(item.Color)
		text.Draw(target, line.Text, face, op)
	}
	return nil
}

func rectangleScreenPath(size geom.Vector2, screen geom.Transformation2D) vector.Path {
	var local vector.Path
	hw, hh := size.X/2, size.Y/2
	local.MoveTo(float32(-hw), float32(-hh))
	local.LineTo(float32(hw), float32(-hh))
	local.LineTo(float32(hw), float32(hh))
	local.LineTo(float32(-hw), float32(hh))
	local.Close()
	var path vector.Path
	path.AddPath(&local, &vector.AddPathOptions{GeoM: GeoM(screen)})
	return path
}

func ellipseScreenPath(radii geom.Vector2, screen geom.Transformation2D) vector.Path {
	var local vector.Path
	local.Arc(0, 0, 1, 0, 2*math.Pi, vector.Clockwise)
	local.Close()
	screen = geom.Identity().Scale(radii).Concat(screen)
	var path vector.Path
	path.AddPath(&local, &vector.AddPathOptions{GeoM: GeoM(screen)})
	return path
}

func lineScreenPath(from, to geom.Vector2) vector.Path {
	var path vector.Path
	path.MoveTo(float32(from.X), float32(from.Y))
	path.LineTo(float32(to.X), float32(to.Y))
	return path
}

func fillOrStroke(target *ebiten.Image, path *vector.Path, clr color.Color, outline bool, strokeWidth float64, blend visual.Blend) error {
	blendOpt, err := mapBlend(blend)
	if err != nil {
		return err
	}
	opts := &vector.DrawPathOptions{AntiAlias: true, Blend: blendOpt}
	opts.ColorScale.ScaleWithColor(clr)
	if outline {
		vector.StrokePath(target, path, &vector.StrokeOptions{Width: float32(strokeWidth)}, opts)
		return nil
	}
	vector.FillPath(target, path, &vector.FillOptions{}, opts)
	return nil
}

// GeoM converts a geom.Transformation2D to ebiten.GeoM.
func GeoM(t geom.Transformation2D) ebiten.GeoM {
	var g ebiten.GeoM
	g.SetElement(0, 0, t.A.X)
	g.SetElement(0, 1, t.B.X)
	g.SetElement(0, 2, t.T.X)
	g.SetElement(1, 0, t.A.Y)
	g.SetElement(1, 1, t.B.Y)
	g.SetElement(1, 2, t.T.Y)

	return g
}

func pureTranslation(v geom.Vector2) geom.Transformation2D {
	return geom.Transformation2D{
		A: geom.Vector2{X: 1, Y: 0},
		B: geom.Vector2{X: 0, Y: 1},
		T: v,
	}
}

func textureColorScale(item render.TextureItem) ebiten.ColorScale {
	var scale ebiten.ColorScale
	if item.Tint != nil {
		scale.ScaleWithColor(item.Tint)
	}
	scale.ScaleAlpha(float32(item.Opacity))
	return scale
}

func mapBlend(blend visual.Blend) (ebiten.Blend, error) {
	switch blend {
	case visual.BlendNormal:
		return ebiten.BlendSourceOver, nil
	case visual.BlendAdditive:
		return ebiten.BlendLighter, nil
	case visual.BlendScreen:
		return ebiten.Blend{
			BlendFactorSourceRGB:        ebiten.BlendFactorOne,
			BlendFactorSourceAlpha:      ebiten.BlendFactorOne,
			BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceColor,
			BlendFactorDestinationAlpha: ebiten.BlendFactorOneMinusSourceAlpha,
			BlendOperationRGB:           ebiten.BlendOperationAdd,
			BlendOperationAlpha:         ebiten.BlendOperationAdd,
		}, nil
	default:
		return ebiten.Blend{}, fmt.Errorf("castrum: ebitrun: mapBlend: invalid blend mode %d", blend)
	}
}
