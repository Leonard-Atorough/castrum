// Command your-first-ecs demonstrates a basic entity, component, and system.
// See the getting-started guide for a full walkthrough.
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
	"github.com/Leonard-Atorough/castrum/sprite"
)

var (
	transformQuery *core.Query2[core.Transform, boxTag]
)

type boxTag struct{}

func Rotate(ctx *core.Context) error {
	for _, comps := range transformQuery.Execute() {
		comps.A.Rotation += ctx.DeltaTime.Seconds() * 2
		comps.MarkChanged()
	}
	return nil
}

func main() {
	g := castrum.New(castrum.WithTitle("Hello World"))

	_, err := g.World().NewEntity(
		core.Transform{},
		boxTag{},
		primitive.Rectangle{
			Size: geom.Vector2{X: 64, Y: 64},
			Style: sprite.Style{
				Color: &color.RGBA{G: 255, A: 255},
			},
		},
	)
	if err != nil {
		panic(err)
	}

	transformQuery = core.NewQuery2[core.Transform, boxTag](g.World())

	g.Schedule().Frame.Prepare.Add(Rotate)

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
}
