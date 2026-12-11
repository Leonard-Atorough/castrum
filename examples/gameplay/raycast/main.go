// Command raycast demonstrates querying synchronized collider state.
// Move the cursor to aim from the marker; the debug overlay shows the hit.
// Run with go run .
package main

import (
	"fmt"
	"image/color"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
)

var (
	markerColor = &color.RGBA{R: 240, G: 220, B: 90, A: 255}
	circleColor = &color.RGBA{R: 90, G: 180, B: 240, A: 255}
	boxColor    = &color.RGBA{R: 190, G: 120, B: 220, A: 255}
	missColor   = &color.RGBA{R: 220, G: 100, B: 100, A: 255}
	hitColor    = &color.RGBA{R: 100, G: 240, B: 130, A: 255}
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum - raycast"),
	)

	world := g.World()
	queries := world.MustResource[*collision.Queries]()
	panel := world.MustResource[*debug.Panel]()
	origin := geom.Vector2{X: -500}

	if _, err := world.NewEntity(
		core.Transform{Position: origin},
		primitive.Ellipse{Radii: geom.Vector2{X: 9, Y: 9},
			Style: sprite.Style{Color: markerColor}},
	); err != nil {
		return err
	}

	if err := addCircleTarget(world, geom.Vector2{X: -180, Y: -120}, 42, 0, circleColor); err != nil {
		return err
	}
	if err := addRectangleTarget(world, geom.Vector2{X: 120, Y: 0}, geom.Vector2{X: 140, Y: 70}, 1, boxColor); err != nil {
		return err
	}
	if err := addCircleTarget(world, geom.Vector2{X: 340, Y: 150}, 56, 0, circleColor); err != nil {
		return err
	}
	if err := addRectangleTarget(world, geom.Vector2{X: 500, Y: -100}, geom.Vector2{X: 120, Y: 80}, 1, boxColor); err != nil {
		return err
	}
	if err := addCircleTarget(world, geom.Vector2{X: 550, Y: 250}, 50, 0, circleColor); err != nil {
		return err
	}

	raycastMask, err := collision.Layers(0, 1)
	if err != nil {
		return err
	}

	beam, err := world.NewEntity(
		core.Transform{Position: origin},
		primitive.Line{To: geom.Vector2{X: 1},
			Style: sprite.Style{StrokeWidth: 3, Color: missColor}},
	)
	if err != nil {
		return err
	}
	panel.Status("aim", "Move the cursor to raycast from the yellow marker.")

	camera := g.MainCamera()
	g.Schedule().Tick.Resolve.Add(func(ctx *core.Context) error {
		current := ctx.World.MustResource[*input.Snapshot]()
		cam, _ := camera.Component[render.Camera](ctx.World)
		end, framed := cam.ScreenToWorld(current.Cursor())
		if !framed {
			return nil
		}
		segment := geom.Segment{Start: origin, End: end}
		hit, found := queries.Raycast(segment, collision.RaycastFilter{
			Mask: raycastMask,
		})

		lineEnd := end.Sub(origin)
		if lineEnd.X == 0 && lineEnd.Y == 0 {
			lineEnd.X = 1
		}
		lineColor := missColor
		if found {
			lineColor = hitColor
			panel.Status("hit", fmt.Sprintf(
				"Entity %d: layers %#x, trigger %t, distance %.0f, shape %v",
				hit.Entity, hit.Collider.Layers,
				hit.Collider.Trigger, hit.Distance,
				hit.Collider.Shape(),
			))
		} else {
			panel.Status("hit", "No hit.")
		}
		return beam.SetComponent(ctx.World, primitive.Line{To: lineEnd,
			Style: sprite.Style{StrokeWidth: 3, Color: lineColor}})
	})

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func addCircleTarget(
	world *core.World,
	position geom.Vector2,
	radius float64,
	layer int,
	tint *color.RGBA,
) error {
	collider, err := collision.NewCircleCollider(geom.Circle{Radius: radius})
	if err != nil {
		return err
	}
	drawable := primitive.Ellipse{
		Radii: geom.Vector2{X: radius, Y: radius},
		Style: sprite.Style{Color: tint},
	}
	return addTarget(world, position, collider, drawable, layer)
}

func addRectangleTarget(
	world *core.World,
	position geom.Vector2,
	size geom.Vector2,
	layer int,
	tint *color.RGBA,
) error {
	collider, err := collision.NewRectangleCollider(geom.RectFromCenterSize(geom.Vector2{}, size))
	if err != nil {
		return err
	}
	drawable := primitive.Rectangle{Size: size, Style: sprite.Style{Color: tint}}
	return addTarget(world, position, collider, drawable, layer)
}

func addTarget(
	world *core.World,
	position geom.Vector2,
	collider collision.Collider,
	drawable any,
	layer int,
) error {
	var err error
	collider.Layers, err = collision.Layers(layer)
	if err != nil {
		return err
	}
	_, err = world.NewEntity(
		core.Transform{Position: position},
		collider,
		drawable,
	)
	return err
}
