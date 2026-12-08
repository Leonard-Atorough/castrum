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
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
)

const (
	screenW, screenH = 1280, 720

	goFont = builtin.Font

	controlsY = 36
	stateY    = 72

	// Simulation-time speed; pausing stops the orbit.
	orbitSpeed = 1.5

	// Frame-time controls remain responsive while paused.
	scaleRate = 1.5
	scaleMin  = 0.25
	scaleMax  = 4
)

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

	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return err
	}

	if _, err := g.World().NewEntity(
		text.Text{Font: goFont, Content: "space: pause/resume  up/down: time scale", Size: 22},
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: controlsY}, Scale: geom.Vector2{X: 1, Y: 1}},
	); err != nil {
		return err
	}
	state, err := g.World().NewEntity(
		text.Text{Font: goFont, Content: "1.00x, running", Size: 28},
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: stateY}, Scale: geom.Vector2{X: 1, Y: 1}},
	)
	if err != nil {
		return err
	}

	if _, err := g.World().NewEntity(
		primitive.Ellipse{Radii: geom.Vector2{X: 12, Y: 12},
			Style: sprite.Style{Color: &color.RGBA{R: 255, G: 200, B: 80, A: 255}}},
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: screenH / 2}},
	); err != nil {
		return err
	}
	inner, err := g.World().NewEntity(
		primitive.Ellipse{Radii: geom.Vector2{X: 20, Y: 20},
			Style: sprite.Style{Color: &color.RGBA{R: 120, G: 220, B: 120, A: 255}}},
		core.Transform{},
	)
	if err != nil {
		return err
	}
	outer, err := g.World().NewEntity(
		primitive.Ellipse{Radii: geom.Vector2{X: 32, Y: 32},
			Style: sprite.Style{Color: &color.RGBA{R: 120, G: 160, B: 220, A: 255}}},
		core.Transform{},
	)
	if err != nil {
		return err
	}

	// The fixed tick follows simulation time: pause stops it and scaling retimes it.
	g.Schedule().Tick.Update.Add(orbitSystem(inner, outer))

	// Frame.Prepare still runs while paused, so controls can resume the game.
	g.Schedule().Frame.Prepare.Add(timeControlSystem(g, state))

	runner := ebitrun.New(ebitrun.WithDebugOverlay())

	runner.Run(g)
	return nil
}

func orbitSystem(inner, outer core.Entity) core.SystemFunc {
	angle := 0.0
	return func(ctx *core.Context) error {
		angle += orbitSpeed * ctx.DeltaTime.Seconds()
		center := geom.Vector2{X: screenW / 2, Y: screenH / 2}
		innerPos := center.Add(geom.Vector2{X: 140 * math.Cos(angle), Y: 140 * math.Sin(angle)})
		outerPos := center.Add(geom.Vector2{X: 240 * math.Cos(angle/2), Y: 240 * math.Sin(angle/2)})
		if err := inner.Update(ctx.World, func(t *core.Transform) { t.Position = innerPos }); err != nil {
			return err
		}
		return outer.Update(ctx.World, func(t *core.Transform) { t.Position = outerPos })
	}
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
