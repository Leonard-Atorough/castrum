// Command your-first-ecs is the companion program to the getting-started
// guide "Creating your first entities, components, and systems"
// (docs/docs/getting started/creating-your-first-ecs.md).
//
// Run from this directory:
//
//	go run .
//
// A window opens showing a green square rotating at 2 radians per second.
package main

import (
	"image/color"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

// transformQuery and panel are declared at package level so the Rotate
// system can use them.
var (
	transformQuery *core.Query
	panel          *debug.Panel
)

func Rotate(ctx *core.Context) error {
	for entry := range transformQuery.Execute() {
		entry.Update(func(transform *core.Transform) {
			transform.Rotation += ctx.DeltaTime.Seconds() * 2
		})
	}
	return nil
}

func main() {
	g := castrum.New(castrum.WithTitle("Hello World"))

	// Create the box entity with a Transform and a visible green Primitive.
	box, err := g.World().NewEntity(
		core.Transform{},
		sprite.Primitive{
			Shape: sprite.ShapeRect,
			Rect:  geom.Vector2{X: 64, Y: 64},
			Style: sprite.Style{
				Color: &color.RGBA{G: 255, A: 255},
			},
		},
	)
	if err != nil {
		panic(err)
	}

	// Build the query once and reuse it across frames.
	transformQuery = core.NewQuery(g.World()).
		With(core.Transform{}).
		Where(func(entry core.Entry) bool {
			return entry.ID() == box.ID()
		})

	if err := g.AddSystem(core.PhaseFrame, "box-rotation", Rotate); err != nil {
		panic(err)
	}

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
}
