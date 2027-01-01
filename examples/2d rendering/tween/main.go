// Command tween demonstrates fixed-time movement and frame-time tint tweens.
//
// Run with go run .
package main

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/tween"
)

const (
	screenW, screenH = 1280, 720
	tweenDuration    = 4 * time.Second
)

type demo struct {
	motion tween.Tween
	tint   tween.Tween
	body   core.Entity
	swatch core.Entity
}

func main() {
	run()
}

func run() {
	g, _ := newGame()
	panel := core.Must(g.World().Resource[*debug.Panel]())
	panel.Status("controls", "space: pause/resume   1: half speed   2: normal speed   3: double speed   R: restart")
	panel.Status("note", "movement tweens on fixed ticks, tint on frame time; both hold their endpoints")

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
}

func newGame() (*castrum.Game, *demo) {
	g := castrum.New(
		castrum.WithTitle("castrum - tween"),
		castrum.WithBindings(input.Bindings{
			"pause":   {input.KeyInput{Key: input.KeySpace}.Binding()},
			"half":    {input.KeyInput{Key: input.Key1}.Binding()},
			"normal":  {input.KeyInput{Key: input.Key2}.Binding()},
			"double":  {input.KeyInput{Key: input.Key3}.Binding()},
			"restart": {input.KeyInput{Key: input.KeyR}.Binding()},
			"quit":    {input.KeyInput{Key: input.KeyEscape}.Binding()},
		}),
	)
	d := &demo{}
	var err error
	d.motion, err = tween.NewTween(tweenDuration, geom.EaseInOutCubic)
	if err != nil {
		panic(err)
	}
	d.tint, err = tween.NewTween(tweenDuration, geom.EaseInOutQuad)
	if err != nil {
		panic(err)
	}
	g.MainCamera().Update(g.World(), func(c *render.Camera) {
		c.Anchor = geom.Vector2{X: -0.5, Y: -0.5}
	})

	start := geom.Vector2{X: 240, Y: 260}
	end := geom.Vector2{X: 1040, Y: 260}
	g.World().NewEntity(
		core.Transform{Position: start},
		primitive.Line{To: end.Sub(start),
			Style: sprite.Style{Outline: true, StrokeWidth: 2, Color: &color.RGBA{R: 100, G: 100, B: 100, A: 255}}},
	)
	d.body = g.World().NewEntity(
		core.Transform{Position: start},
		primitive.Ellipse{Radii: geom.Vector2{X: 24, Y: 24},
			Style: sprite.Style{Color: &color.RGBA{R: 100, G: 220, B: 140, A: 255}, Layer: 1}},
	)
	d.swatch = g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: 480}},
		primitive.Rectangle{Size: geom.Vector2{X: 240, Y: 120},
			Style: sprite.Style{Color: &color.RGBA{R: 255, G: 180, B: 60, A: 255}}},
	)

	g.Schedule().Tick.Update.Add(core.SystemFunc(func(ctx *core.Context) {
		weight, err := d.motion.Update(ctx.DeltaTime)
		if err != nil {
			panic(err)
		}
		d.body.Update(ctx.World, func(t *core.Transform) {
			t.Position = start.Lerp(end, weight)
		})
	}))
	g.Schedule().Frame.Prepare.Add(core.SystemFunc(func(ctx *core.Context) {
		actions := core.Must(ctx.World.Resource[input.Actions]())
		panel := core.Must(g.World().Resource[*debug.Panel]())
		if actions.JustPressed("pause") {
			if g.Paused() {
				g.Resume()
				panel.Message("resumed")
			} else {
				g.Pause()
				panel.Message("paused - the tint keeps tweening")
			}
		}
		for _, speed := range []struct {
			action input.Action
			scale  float64
		}{
			{"half", 0.5},
			{"normal", 1},
			{"double", 2},
		} {
			if actions.JustPressed(speed.action) {
				if err := g.SetTimeScale(speed.scale); err != nil {
					panic(err)
				}
				panel.Message(fmt.Sprintf("simulation: %.1fx", speed.scale))
			}
		}
		if actions.JustPressed("restart") {
			d.motion.Reset()
			d.tint.Reset()
			panel.Message("both tweens restarted")
		}
		if actions.JustPressed("quit") {
			_ = g.Quit()
		}
	}))
	g.Schedule().Frame.Present.Add(core.SystemFunc(func(ctx *core.Context) {
		weight, err := d.tint.Update(ctx.DeltaTime)
		if err != nil {
			panic(err)
		}
		core.Must(ctx.World.Resource[*debug.Panel]()).Status("tweens", fmt.Sprintf("simulation: %.1fx   paused: %t   motion %.3f (complete %t)   tint %.3f (complete %t)",
			g.TimeScale(), g.Paused(),
			d.motion.Progress(), d.motion.IsComplete(),
			d.tint.Progress(), d.tint.IsComplete()))
		d.swatch.Update(ctx.World, func(s *primitive.Rectangle) {
			s.Style.Color = &color.RGBA{
				R: uint8(math.Round(geom.Lerp(255, 80, weight))),
				G: uint8(math.Round(geom.Lerp(180, 160, weight))),
				B: uint8(math.Round(geom.Lerp(60, 255, weight))),
				A: 255,
			}
		})
	}))
	return g, d
}
