package ebitrun

import (
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
)

func newEngineDrawFunc(collector *render.Collector, provider *TextureProvider, fonts *FontProvider) DrawFunc {
	return DrawFunc(func(ctx *core.Context, screen *ebiten.Image, alpha float64) error {
		list, err := collector.Collect(ctx, alpha)
		if err != nil {
			return err
		}
		camera, ok := collector.FoldedCamera()
		if !ok {
			return nil
		}
		return drawList(screen, camera, list, provider, fonts)
	})
}

func drawList(screen *ebiten.Image, camera render.Camera, list render.DrawList, provider *TextureProvider, fonts *FontProvider) error {
	var errs []error
	for _, item := range list.Items {
		if err := drawItem(screen, camera, item, provider, fonts); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func drawItem(screen *ebiten.Image, camera render.Camera, item render.DrawItem, provider *TextureProvider, fonts *FontProvider) error {
	zoom, framed := camera.Zoom()
	if !framed {
		return errors.New("ebitrun: draw without a framed camera")
	}
	rotation, _ := camera.Rotation()
	switch p := item.Payload().(type) {
	case render.TextureDraw:
		return drawTexture(screen, camera, zoom, rotation, item, p, provider)
	case render.TextDraw:
		return drawText(screen, camera, zoom, rotation, item, p, fonts)
	case render.ShapeDraw:
		return drawShape(screen, camera, zoom, rotation, item, p)
	default:
		return fmt.Errorf("ebitrun: unknown draw item payload type: %T", p)
	}
}

func itemGeoM(half, scale, pos geom.Vector2, rotation float64) ebiten.GeoM {
	var geo ebiten.GeoM
	geo.Translate(-half.X, -half.Y)
	geo.Scale(scale.X, scale.Y)
	geo.Rotate(rotation)
	geo.Translate(pos.X, pos.Y)
	return geo
}

func drawTexture(screen *ebiten.Image, camera render.Camera, zoom, rotation float64, item render.DrawItem, p render.TextureDraw, provider *TextureProvider) error {
	var img *ebiten.Image
	var err error
	if p.Rect.Empty() {
		img, err = provider.Texture(p.Texture)
	} else {
		img, err = provider.SubImageRect(p.Texture, p.Rect)
	}
	if err != nil {
		return err
	}

	screenPos, _ := camera.WorldToScreen(item.Position)
	scale := geom.Vector2{X: item.Scale.X * zoom, Y: item.Scale.Y * zoom}
	if p.FlipH {
		scale.X = -scale.X
	}
	if p.FlipV {
		scale.Y = -scale.Y
	}
	half := geom.Vector2{X: float64(img.Bounds().Dx()) / 2, Y: float64(img.Bounds().Dy()) / 2}
	op := &ebiten.DrawImageOptions{GeoM: itemGeoM(half, scale, screenPos, item.Rotation-rotation)}

	// ScaleWithColor applies tint and opacity together.
	if item.Color != nil {
		op.ColorScale.ScaleWithColor(item.Color)
	}

	screen.DrawImage(img, op)
	return nil
}

func drawShape(screen *ebiten.Image, camera render.Camera, zoom, rotation float64, item render.DrawItem, p render.ShapeDraw) error {
	rot := item.Rotation - rotation

	switch shape := p.Shape.(type) {
	case sprite.RectShape:
		center, _ := camera.WorldToScreen(item.Position)
		corners := rectCorners(center, shape.Size, item.Scale, zoom, rot)
		var path vector.Path
		path.MoveTo(float32(corners[0].X), float32(corners[0].Y))
		for _, corner := range corners[1:] {
			path.LineTo(float32(corner.X), float32(corner.Y))
		}
		path.Close()
		fillOrStrokePath(screen, &path, item.Color, p, zoom)
	case sprite.CircleShape:
		center, _ := camera.WorldToScreen(item.Position)
		points := ellipsePoints(center, shape.Radii, item.Scale, zoom, rot)
		var path vector.Path
		path.MoveTo(float32(points[0].X), float32(points[0].Y))
		for q := 1; q < 12; q += 3 {
			anchor := (q + 2) % 12
			path.CubicTo(
				float32(points[q].X), float32(points[q].Y),
				float32(points[q+1].X), float32(points[q+1].Y),
				float32(points[anchor].X), float32(points[anchor].Y))
		}
		path.Close()
		fillOrStrokePath(screen, &path, item.Color, p, zoom)
	case sprite.LineShape:
		start, _ := camera.WorldToScreen(item.Position)
		from := offsetPoint(start, shape.From, item.Scale, zoom, rot)
		to := offsetPoint(start, shape.To, item.Scale, zoom, rot)
		vector.StrokeLine(screen, float32(from.X), float32(from.Y), float32(to.X), float32(to.Y),
			float32(p.StrokeWidth*zoom), item.Color, true)
	default:
		return fmt.Errorf("ebitrun: unknown shape type: %T", p.Shape)
	}
	return nil
}

func rectCorners(center, size, scale geom.Vector2, zoom, rotation float64) [4]geom.Vector2 {
	half := geom.Vector2{
		X: size.X * math.Abs(scale.X) * zoom / 2,
		Y: size.Y * math.Abs(scale.Y) * zoom / 2,
	}
	corners := [4]geom.Vector2{
		{X: -half.X, Y: -half.Y},
		{X: half.X, Y: -half.Y},
		{X: half.X, Y: half.Y},
		{X: -half.X, Y: half.Y},
	}
	for i, corner := range corners {
		corners[i] = center.Add(corner.Rotate(rotation))
	}
	return corners
}

func ellipsePoints(center, radii, scale geom.Vector2, zoom, rotation float64) [12]geom.Vector2 {
	k := 4 * (math.Sqrt(2) - 1) / 3

	rx := radii.X * math.Abs(scale.X) * zoom
	ry := radii.Y * math.Abs(scale.Y) * zoom

	points := [12]geom.Vector2{
		{X: rx, Y: 0},
		{X: rx, Y: k * ry},
		{X: k * rx, Y: ry},
		{X: 0, Y: ry},
		{X: -k * rx, Y: ry},
		{X: -rx, Y: k * ry},
		{X: -rx, Y: 0},
		{X: -rx, Y: -k * ry},
		{X: -k * rx, Y: -ry},
		{X: 0, Y: -ry},
		{X: k * rx, Y: -ry},
		{X: rx, Y: -k * ry},
	}

	for i, p := range points {
		points[i] = center.Add(p.Rotate(rotation))
	}
	return points
}

func fillOrStrokePath(screen *ebiten.Image, path *vector.Path, clr color.Color, p render.ShapeDraw, zoom float64) {
	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(clr)
	if p.Outline {
		vector.StrokePath(screen, path,
			&vector.StrokeOptions{Width: float32(p.StrokeWidth * zoom)}, opts)
		return
	}
	vector.FillPath(screen, path, &vector.FillOptions{}, opts)
}

func offsetPoint(start, offset, scale geom.Vector2, zoom, rotation float64) geom.Vector2 {
	scaled := geom.Vector2{
		X: offset.X * scale.X * zoom,
		Y: offset.Y * scale.Y * zoom,
	}
	return start.Add(scaled.Rotate(rotation))
}

func drawText(screen *ebiten.Image, camera render.Camera, zoom, rotation float64, item render.DrawItem, p render.TextDraw, fonts *FontProvider) error {
	face, err := fonts.Face(p.Font, p.Size)
	if err != nil {
		return err
	}

	screenPos, _ := camera.WorldToScreen(item.Position)
	scale := geom.Vector2{X: item.Scale.X * zoom, Y: item.Scale.Y * zoom}
	half := geom.Vector2{X: p.Bounds.X / 2, Y: p.Bounds.Y / 2}
	op := &text.DrawOptions{GeoM: itemGeoM(half, scale, screenPos, item.Rotation-rotation)}
	op.ColorScale.ScaleWithColor(item.Color)
	text.Draw(screen, p.Text, face, op)
	return nil
}
