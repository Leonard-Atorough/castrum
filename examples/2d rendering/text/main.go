// Command text demonstrates explicit line breaks, word wrapping, alignment,
// anchors, styling, and a changing score. Text uses the built-in font when no
// font is specified; the engine computes its layout before drawing.
//
// Run from this directory:
//
//	go run .
package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
)

const screenW, screenH = 1280, 720

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g, err := newGame()
	if err != nil {
		return err
	}
	ebitrun.New().Run(g)
	return nil
}

func newGame() (*castrum.Game, error) {
	g := castrum.New(castrum.WithTitle("castrum - text"))
	if err := g.MainCamera().Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return nil, err
	}

	if _, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: 80}},
		text.Text{Content: "hello, castrum", Size: 48},
	); err != nil {
		return nil, err
	}

	if _, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: 100, Y: 200}},
		text.Text{
			Content: "Explicit line breaks\ncan align right",
			Size:    28,
			TextLayout: text.TextLayout{
				Align: text.AlignRight, AnchorX: text.AnchorXLeft, AnchorY: text.AnchorYTop, LineSpacing: 8,
			},
		},
	); err != nil {
		return nil, err
	}

	if _, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: 700, Y: 200}},
		text.Text{
			Content: "Word wrapping breaks this paragraph into lines without splitting words.",
			Size:    28,
			TextLayout: text.TextLayout{
				Wrap: text.WrapWord, MaxWidth: 380, Align: text.AlignLeft,
				AnchorX: text.AnchorXLeft, AnchorY: text.AnchorYTop, LineSpacing: 8,
			},
		},
	); err != nil {
		return nil, err
	}

	score, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: 320, Y: 500}},
		text.Text{Content: "score: 0", Size: 32},
	)
	if err != nil {
		return nil, err
	}

	if _, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: 900, Y: 500}, Scale: geom.Vector2{X: 1.25, Y: 1.25}},
		text.Text{
			Content: "tinted and scaled",
			Size:    24,
			Style:   sprite.Style{Color: &color.RGBA{R: 120, G: 200, B: 255, A: 255}},
		},
	); err != nil {
		return nil, err
	}

	elapsed := time.Duration(0)
	if err := g.AddSystem(core.PhaseFixed, "score", func(ctx *core.Context) error {
		elapsed += ctx.DeltaTime
		return score.Update(ctx.World, func(s *text.Text) {
			s.Content = fmt.Sprintf("score: %d", int(elapsed.Seconds()))
		})
	}); err != nil {
		return nil, err
	}

	return g, nil
}
