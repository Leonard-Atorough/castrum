package ebitrun

import (
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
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
		return fmt.Errorf("ebitrun: render: target is %T, want ScreenTarget", target)
	}

	view, ok := camera.ViewMatrix()
	if !ok {
		return errors.New("ebitrun: render: without a framed camera")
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
		case render.BucketShape:
			err = r.drawShape(screen.Image, view, zoom, frame.Shapes[key.Index])
		default:
			err = fmt.Errorf("ebitrun: render: unknown bucket %d", key.Bucket)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (r *EngineRenderer) drawTexture(target *ebiten.Image, view geom.Transformation2D, item render.TextureItem) error {
	if math.IsNaN(item.Opacity) || item.Opacity < 0 || item.Opacity > 1 {
		return fmt.Errorf("ebitrun: render: texture %q opacity %v is outside [0, 1]", item.Texture, item.Opacity)
	}
	var img *ebiten.Image
	var w, h float64
	if item.Rect.Empty() {
		var err error
		img, err = r.textures.Texture(item.Texture)
		if err != nil {
			return err
		}
		b := img.Bounds()
		w, h = float64(b.Dx()), float64(b.Dy())
	} else {
		var err error
		img, err = r.textures.SubImageRect(item.Texture, item.Rect)
		if err != nil {
			return err
		}
		w = float64(item.Rect.Dx())
		h = float64(item.Rect.Dy())
	}
	if img == nil {
		return fmt.Errorf("ebitrun: render: texture %q unavailable", item.Texture)
	}

	// model: image-local → world. Flips mirror the axes around the center.
	model := geom.NewTransformation2D(item.Transform.Pos, item.Transform.Rot, item.Transform.Scale)
	if item.FlipH {
		model.A = model.A.Neg()
	}
	if item.FlipV {
		model.B = model.B.Neg()
	}
	// center: image anchored at center, not upper-left; then view: → pixels.
	center := pureTranslation(geom.Vector2{X: -w / 2, Y: -h / 2})
	screen := center.Concat(model).Concat(view)

	op := &ebiten.DrawImageOptions{GeoM: GeoM(screen), ColorScale: textureColorScale(item)}
	target.DrawImage(img, op)
	return nil
}

func (r *EngineRenderer) drawText(target *ebiten.Image, view geom.Transformation2D, item render.TextItem) error {
	face, err := r.fonts.Face(item.Font, item.Size)
	if err != nil {
		return err
	}

	model := geom.NewTransformation2D(item.Transform.Pos, item.Transform.Rot, item.Transform.Scale)
	center := pureTranslation(geom.Vector2{X: -item.Bounds.X / 2, Y: -item.Bounds.Y / 2})
	screen := center.Concat(model).Concat(view)

	op := &text.DrawOptions{GeoM: GeoM(screen)}
	op.ColorScale.ScaleWithColor(item.Color)
	text.Draw(target, item.Text, face, op)
	return nil
}

func (r *EngineRenderer) drawShape(target *ebiten.Image, view geom.Transformation2D, zoom float64, item render.ShapeItem) error {
	screen := geom.NewTransformation2D(item.Transform.Pos, item.Transform.Rot, item.Transform.Scale).Concat(view)

	if line, ok := item.Shape.(sprite.LineShape); ok {
		from := screen.MapPoint(line.From)
		to := screen.MapPoint(line.To)
		vector.StrokeLine(target, float32(from.X), float32(from.Y),
			float32(to.X), float32(to.Y), float32(item.StrokeWidth*zoom), item.Color, true)
		return nil
	}

	path, ok := shapeScreenPath(item.Shape, screen)
	if !ok {
		return fmt.Errorf("ebitrun: render: unknown shape type: %T", item.Shape)
	}
	fillOrStroke(target, &path, item.Color, item.Outline, item.StrokeWidth*zoom)
	return nil
}

func shapeScreenPath(shape sprite.DrawShape, screen geom.Transformation2D) (vector.Path, bool) {
	var local vector.Path
	switch shape := shape.(type) {
	case sprite.RectShape:
		hw, hh := shape.Size.X/2, shape.Size.Y/2
		local.MoveTo(float32(-hw), float32(-hh))
		local.LineTo(float32(hw), float32(-hh))
		local.LineTo(float32(hw), float32(hh))
		local.LineTo(float32(-hw), float32(hh))
		local.Close()
	case sprite.CircleShape:
		local.Arc(0, 0, 1, 0, 2*math.Pi, vector.Clockwise)
		local.Close()
		screen = geom.Identity().Scale(shape.Radii).Concat(screen)
	default:
		return vector.Path{}, false
	}

	var path vector.Path
	path.AddPath(&local, &vector.AddPathOptions{GeoM: GeoM(screen)})
	return path, true
}

func fillOrStroke(target *ebiten.Image, path *vector.Path, clr color.Color, outline bool, strokeWidth float64) {
	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(clr)
	if outline {
		vector.StrokePath(target, path, &vector.StrokeOptions{Width: float32(strokeWidth)}, opts)
		return
	}
	vector.FillPath(target, path, &vector.FillOptions{}, opts)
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
