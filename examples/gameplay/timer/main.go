// Command timer demonstrates one-shot, repeating, paused, and grouped timers.
// Completions stay readable; pausing a group stops accumulation without
// changing the timers' Running fields.
// Press R to restart, Space to start a paused timer, and P to pause the combat group.
// Run with go run .
package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/gametime"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
)

const (
	screenW, screenH = 1280, 720

	barWidth  = 220
	barHeight = 48

	rowY0, rowDY = 160, 120

	oneShotDuration = 3 * time.Second
	pulseDuration   = 1 * time.Second
	heldDuration    = 2 * time.Second

	combatDuration = 2 * time.Second
	uiDuration     = 1500 * time.Millisecond

	combatGroup = "combat"
	uiGroup     = "ui"
)

var (
	pendingColor = &color.RGBA{R: 120, G: 120, B: 120, A: 255}
	runningColor = &color.RGBA{R: 110, G: 170, B: 230, A: 255}
	firedColor   = &color.RGBA{R: 110, G: 220, B: 120, A: 255}
	flashColor   = &color.RGBA{R: 240, G: 220, B: 90, A: 255}
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	bindings := input.Bindings{
		"restart_one_shot":    {input.KeyInput{Key: input.KeyR}.Binding()},
		"start_held":          {input.KeyInput{Key: input.KeySpace}.Binding()},
		"toggle_combat_group": {input.KeyInput{Key: input.KeyP}.Binding()},
	}

	g := castrum.New(
		castrum.WithTitle("castrum - timers"),
		castrum.WithBindings(bindings),
	)

	groups := g.World().MustResource[*gametime.Groups]()

	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return err
	}

	oneShot, err := spawnBar(g.World(), rowY0, oneShotDuration, false, "")
	if err != nil {
		return err
	}

	// Repeating timers carry overshoot into the next interval.
	pulse, err := spawnBar(g.World(), rowY0+rowDY, pulseDuration, true, "")
	if err != nil {
		return err
	}

	// NewTimer starts timers running, so pause this one before the loop.
	held, err := spawnBar(g.World(), rowY0+2*rowDY, heldDuration, false, "")
	if err != nil {
		return err
	}
	if err := held.Update(g.World(), func(t *gametime.Timer) { t.Running = false }); err != nil {
		return err
	}

	// Group pauses do not change the timers' Running fields.
	combat, err := spawnBar(g.World(), rowY0+3*rowDY, combatDuration, true, combatGroup)
	if err != nil {
		return err
	}
	ui, err := spawnBar(g.World(), rowY0+4*rowDY, uiDuration, true, uiGroup)
	if err != nil {
		return err
	}

	panel := g.World().MustResource[*debug.Panel]()

	panel.Status("controls", "R restarts the one-shot; SPACE starts the paused timer; P pauses the combat group")

	g.Schedule().Tick.Prepare.Add(func(ctx *core.Context) error {
		actions := ctx.World.MustResource[input.Actions]()

		if actions.Pressed("restart_one_shot") {
			if err := oneShot.Update(ctx.World, func(t *gametime.Timer) { t.Restart() }); err != nil {
				return err
			}
			panel.Message("one-shot restarted")
		}

		if actions.Pressed("start_held") {
			if err := held.Update(ctx.World, func(t *gametime.Timer) { t.Running = true }); err != nil {
				return err
			}
			panel.Message("paused timer started")
		}

		if actions.Pressed("toggle_combat_group") {
			if groups.Paused(combatGroup) {
				groups.Resume(combatGroup)
				panel.Message("combat group resumed")
			} else {
				groups.Pause(combatGroup)
				panel.Message("combat group paused - the ui group keeps counting")
			}
		}

		oneShotColor := runningColor
		if oneShotTimer, _ := oneShot.Component[gametime.Timer](ctx.World); oneShotTimer.CompletedOn != 0 {
			oneShotColor = firedColor
		}
		if oneShotTimer, _ := oneShot.Component[gametime.Timer](ctx.World); oneShotTimer.JustCompleted(ctx.Tick) {
			panel.Message("one-shot fired")
		}
		if err := oneShot.SetComponent(ctx.World, barSprite(oneShotColor)); err != nil {
			return err
		}

		pulseColor := runningColor
		if pulseTimer, _ := pulse.Component[gametime.Timer](ctx.World); pulseTimer.JustCompleted(ctx.Tick) {
			pulseColor = flashColor
			panel.Message(fmt.Sprintf("repeating pulse completed on tick %d", ctx.Tick))
		}
		if err := pulse.SetComponent(ctx.World, barSprite(pulseColor)); err != nil {
			return err
		}

		heldColor := pendingColor
		if heldTimer, _ := held.Component[gametime.Timer](ctx.World); heldTimer.HasCompleted() {
			heldColor = firedColor
		} else if heldTimer.Running {
			heldColor = runningColor
		}
		if err := held.SetComponent(ctx.World, barSprite(heldColor)); err != nil {
			return err
		}

		combatColor := runningColor
		if combatTimer, _ := combat.Component[gametime.Timer](ctx.World); combatTimer.JustCompleted(ctx.Tick) {
			combatColor = flashColor
			panel.Message(fmt.Sprintf("combat timer completed on tick %d", ctx.Tick))
		} else if groups.Paused(combatGroup) {
			combatColor = pendingColor
		}
		if err := combat.SetComponent(ctx.World, barSprite(combatColor)); err != nil {
			return err
		}
		uiColor := runningColor
		if uiTimer, _ := ui.Component[gametime.Timer](ctx.World); uiTimer.JustCompleted(ctx.Tick) {
			uiColor = flashColor
			panel.Message(fmt.Sprintf("ui timer completed on tick %d", ctx.Tick))
		}
		return ui.SetComponent(ctx.World, barSprite(uiColor))
	})

	runner := ebitrun.New(ebitrun.WithDebugOverlay())

	runner.Run(g)
	return nil
}

// spawnBar creates a timer entity with a bar display.
func spawnBar(world *core.World, y float64, duration time.Duration, repeating bool, group string) (core.Entity, error) {
	timer := gametime.NewTimer(duration, repeating)
	timer.Group = group
	return world.NewEntity(
		core.Transform{Position: geom.Vector2{X: barWidth / 2, Y: y}},
		barSprite(runningColor),
		timer,
	)
}

func barSprite(fill *color.RGBA) primitive.Rectangle {
	return primitive.Rectangle{Size: geom.Vector2{X: barWidth, Y: barHeight},
		Style: sprite.Style{Color: fill}}
}
