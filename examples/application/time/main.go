// Command time-control demonstrates pausing and scaling simulation time
// independently of frame-time controls. The HUD stays live while paused.
//
// Press Space to pause and use the arrow keys to change the time scale.
// Run with go run .
package main

import (
	"fmt"
	"image/color"
	"math"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
)

const (
	screenW, screenH = 1280, 720

	goFont = builtin.Font

	controlsY = 36
	stateY    = 72

	// Frame-time controls remain responsive while paused.
	scaleRate = 1.5
	scaleMin  = 0.25
	scaleMax  = 4
)

type planetData struct {
	name         string
	orbit        float64
	size         float64
	orbitalSpeed float64
	color        color.RGBA
}

type orbit struct {
	distance float64
	speed    float64 // angular speed in rad/s
	angle    float64
}

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func timeBindings() input.Bindings {
	return input.Bindings{
		"pause": []input.Input{
			input.KeyInput{Key: input.KeySpace}.Binding(),
			input.KeyInput{Key: input.KeyP}.Binding(),
		},
		"speed_up": []input.Input{
			input.KeyInput{Key: input.KeyArrowUp}.Binding(),
			input.KeyInput{Key: input.KeyW}.Binding(),
		},
		"slow_down": []input.Input{
			input.KeyInput{Key: input.KeyArrowDown}.Binding(),
			input.KeyInput{Key: input.KeyS}.Binding(),
		},
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum — time control"),
		castrum.WithBindings(timeBindings()),
	)
	if err := builtin.Register(g.World().MustResource[*asset.Loader]()); err != nil {
		return err
	}

	window, err := g.World().Resource[render.Window]()
	if err != nil {
		return err
	}

	vp := window.Viewport()
	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = vp.Center()
	}); err != nil {
		return err
	}

	if _, err := g.World().NewEntity(
		text.Text{Font: goFont, Content: "space: pause/resume  up/down: time scale", Size: 22},
		core.Transform{Position: geom.Vector2{X: vp.Center().X, Y: controlsY}, Scale: geom.Vector2{X: 1, Y: 1}},
	); err != nil {
		return err
	}
	state, err := g.World().NewEntity(
		text.Text{Font: goFont, Content: "1.00x, running", Size: 28},
		core.Transform{Position: geom.Vector2{X: vp.Center().X, Y: stateY}, Scale: geom.Vector2{X: 1, Y: 1}},
	)
	if err != nil {
		return err
	}

	if _, err := g.World().NewEntity(
		primitive.Ellipse{Radii: geom.Vector2{X: 12, Y: 12},
			Style: sprite.Style{Color: &color.RGBA{R: 255, G: 200, B: 80, A: 255}}},
		core.Transform{Position: vp.Center()},
	); err != nil {
		return err
	}

	var planets = []planetData{
		{name: "Mercury", orbit: 90, size: 10, orbitalSpeed: 2, color: color.RGBA{120, 220, 120, 255}},
		{name: "Venus", orbit: 165, size: 24, orbitalSpeed: 0.6, color: color.RGBA{120, 160, 220, 255}},
		{name: "Earth", orbit: 225, size: 26, orbitalSpeed: 0.5, color: color.RGBA{220, 120, 120, 255}},
		{name: "Mars", orbit: 342, size: 14, orbitalSpeed: 0.4, color: color.RGBA{200, 200, 100, 255}},
	}
	if err := spawnPlanets(g.World(), vp.Center(), planets...); err != nil {
		return err
	}

	// The fixed tick follows simulation time and will pause with it.
	orbitQuery := core.NewQuery2[core.Transform, orbit](g.World())
	g.Schedule().Tick.Update.Add(orbitSystem(orbitQuery, vp.Center()))

	// Frame.Prepare still runs while paused, so controls can resume the game.
	g.Schedule().Frame.Prepare.Add(timeControlSystem(g, state))

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func orbitSystem(query *core.Query2[core.Transform, orbit], vpCenter geom.Vector2) core.SystemFunc {

	return func(ctx *core.Context) error {
		for _, rows := range query.Execute() {
			dt := ctx.DeltaTime.Seconds()
			rows.B.angle += rows.B.speed * dt
			center := vpCenter
			pos := center.Add(geom.Vector2{X: rows.B.distance * math.Cos(rows.B.angle), Y: rows.B.distance * math.Sin(rows.B.angle)})
			rows.A.Position = pos
		}
		return nil
	}
}

func spawnPlanets(world *core.World, center geom.Vector2, data ...planetData) error {
	for _, p := range data {
		_, err := world.NewEntity(
			primitive.Ellipse{Radii: geom.Vector2{X: p.size, Y: p.size}, Style: sprite.Style{Color: &p.color, Layer: 1}},
			text.Text{Font: goFont, Content: p.name, Size: 12, Style: sprite.Style{Layer: 1}},
			core.Transform{},
			orbit{distance: p.orbit, speed: p.orbitalSpeed},
		)
		if err != nil {
			return err
		}
		// orbital path
		_, err = world.NewEntity(
			primitive.Ellipse{
				Radii: geom.Vector2{X: p.orbit, Y: p.orbit},
				Style: sprite.Style{
					Color:       &color.RGBA{100, 100, 100, 255},
					Outline:     true,
					StrokeWidth: 2,
				},
			},
			core.Transform{Position: center},
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func timeControlSystem(g *castrum.Game, state core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		actions := ctx.World.MustResource[input.Actions]()
		if actions.JustPressed("pause") {
			if g.Paused() {
				g.Resume()
			} else {
				g.Pause()
			}
		}
		if actions.Held("speed_up") || actions.Held("slow_down") {
			change := scaleRate * ctx.DeltaTime.Seconds()
			if !actions.Held("speed_up") {
				change = -change
			}
			next := math.Max(scaleMin, math.Min(scaleMax, g.TimeScale()+change))
			if err := g.SetTimeScale(next); err != nil {
				return err
			}
		}

		word := "running"
		if g.Paused() {
			word = "paused"
		}
		return state.Update(ctx.World, func(x *text.Text) {
			x.Content = fmt.Sprintf("%.2fx, %s", g.TimeScale(), word)
		})
	}
}
