// Command blend-modes compares primitive blend modes.
//
// Run with go run .
package main

import (
	"image/color"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/text"
	"github.com/Leonard-Atorough/castrum/visual"
)

const (
	screenW = 1280
	screenH = 720
	panelY  = 400
)

type blendExample struct {
	name  string
	blend visual.Blend
}

func main() {
	g, err := newGame()
	if err != nil {
		panic(err)
	}
	ebitrun.New().Run(g)
}

func newGame() (*castrum.Game, error) {
	g := castrum.New(castrum.WithTitle("castrum - blend modes"))
	g.MainCamera().Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	})

	spawn := func(component any, position geom.Vector2) error {
		components := []any{component, core.Transform{Position: position}}
		if err := core.ValidateComponents(components...); err != nil {
			return err
		}
		g.World().NewEntity(components...)
		return nil
	}

	if err := spawn(text.Text{
		Content: "Primitive blend modes",
		Size:    40,
		Style: visual.Style{
			Color: &color.RGBA{R: 235, G: 240, B: 255, A: 255},
			Layer: 3,
		},
	}, geom.Vector2{X: screenW / 2, Y: 55}); err != nil {
		return nil, err
	}
	if err := spawn(text.Text{
		Content: "Same charcoal background and translucent ellipses; only the blend mode changes.",
		Size:    20,
		Style: visual.Style{
			Color: &color.RGBA{R: 175, G: 185, B: 205, A: 255},
			Layer: 3,
		},
	}, geom.Vector2{X: screenW / 2, Y: 110}); err != nil {
		return nil, err
	}

	examples := []blendExample{
		{name: "Normal", blend: visual.BlendNormal},
		{name: "Additive", blend: visual.BlendAdditive},
		{name: "Screen", blend: visual.BlendScreen},
	}
	centers := []float64{220, 640, 1060}
	for i, example := range examples {
		x := centers[i]
		if err := spawn(text.Text{
			Content: example.name,
			Size:    28,
			Style: visual.Style{
				Color: &color.RGBA{R: 240, G: 240, B: 245, A: 255},
				Layer: 3,
			},
		}, geom.Vector2{X: x, Y: 165}); err != nil {
			return nil, err
		}
		if err := spawn(primitive.Rectangle{
			Size: geom.Vector2{X: 350, Y: 420},
			Style: visual.Style{
				Color: &color.RGBA{R: 34, G: 38, B: 52, A: 255},
				Layer: 0,
			},
		}, geom.Vector2{X: x, Y: panelY}); err != nil {
			return nil, err
		}
		for _, oval := range []struct {
			offset float64
			color  *color.RGBA
			order  int8
		}{
			{offset: -58, color: &color.RGBA{R: 190, G: 38, B: 12, A: 190}, order: -1},
			{offset: 58, color: &color.RGBA{R: 12, G: 82, B: 190, A: 190}, order: 1},
		} {
			if err := spawn(primitive.Ellipse{
				Radii: geom.Vector2{X: 112, Y: 118},
				Style: visual.Style{
					Color:     oval.color,
					Layer:     1,
					SortOrder: oval.order,
					Blend:     example.blend,
				},
			}, geom.Vector2{X: x + oval.offset, Y: panelY}); err != nil {
				return nil, err
			}
		}
	}

	return g, nil
}
