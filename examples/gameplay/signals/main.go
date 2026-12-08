// Command signals demonstrates timer completions and custom signals in a
// repeating launch sequence.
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
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/signal"
	"github.com/Leonard-Atorough/castrum/sprite"
)

const (
	screenW, screenH = 1280, 720

	injectorW, injectorH = 220, 48
	injectorY            = 620

	coreX, coreY = 640, 320

	maxCharge   = 5
	coreBase    = 80
	chargeStep  = 24
	flashTicks  = 5
	flightSpeed = 14

	injectInterval = time.Second
	countdownLen   = 3 * time.Second

	// ticksPerHalfSecond drives the countdown blink.
	ticksPerHalfSecond = 30
)

var (
	runningColor = &color.RGBA{R: 110, G: 170, B: 230, A: 255}
	flashColor   = &color.RGBA{R: 240, G: 220, B: 90, A: 255}
	chargedColor = &color.RGBA{R: 240, G: 200, B: 60, A: 255}
	countdownOn  = &color.RGBA{R: 230, G: 90, B: 90, A: 255}
	countdownOff = &color.RGBA{R: 120, G: 50, B: 50, A: 255}
)

// coreCharged marks a fully charged core.
type coreCharged struct{}

// launched marks the countdown finishing.
type launched struct {
	tick uint64
}

type phase int

const (
	charging phase = iota
	countdown
	flying
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum - signals"),
	)

	hub := g.World().MustResource[*signal.Hub]()
	panel := g.World().MustResource[*debug.Panel]()

	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return err
	}

	injector, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: injectorW / 2, Y: injectorY}},
		barSprite(runningColor),
		gametime.NewTimer(injectInterval, true),
	)
	if err != nil {
		return err
	}

	// Start paused; the sequence starts the countdown when the core charges.
	countdownTimer, err := g.World().NewEntity(gametime.NewTimer(countdownLen, false))
	if err != nil {
		return err
	}
	if err := countdownTimer.Update(g.World(), func(t *gametime.Timer) { t.Running = false }); err != nil {
		return err
	}

	coreEntity, err := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: coreX, Y: coreY}},
		coreSprite(coreBase, runningColor),
	)
	if err != nil {
		return err
	}

	// Frame presentation uses independent readers for both game signals.
	chargedFrame := hub.NewReader[coreCharged]()
	launchedFrame := hub.NewReader[launched]()

	// State changes are driven by consumed signals.
	state := &sequence{
		phase:     charging,
		injector:  injector,
		countdown: countdownTimer,
		core:      coreEntity,
	}

	// Translate timer completions into charge and launch signals.
	update := g.Schedule().Tick.Update
	update.System("core.charge", hub.Consumer(func(ctx *core.Context, c gametime.Completed) error {
		switch c.Entity {
		case injector:
			state.flash = flashTicks
			state.injections++
			if state.phase == charging {
				state.charge++
				panel.Message(fmt.Sprintf("tick %d: charge %d/%d", ctx.Tick, state.charge, maxCharge))
				if state.charge >= maxCharge {
					hub.Emit(coreCharged{})
				}
			}
		case countdownTimer:
			if state.phase == countdown {
				hub.Emit(launched{tick: ctx.Tick})
			}
		}
		return nil
	}))

	// Run after core.charge to handle coreCharged in the same tick.
	update.System("core.sequence", hub.Consumer(func(ctx *core.Context, c coreCharged) error {
		state.phase = countdown
		return state.countdown.Update(ctx.World, func(t *gametime.Timer) { t.Running = true })
	})).After("core.charge")

	// Start flight when launched is observed.
	update.System("core.flight", hub.Consumer(func(_ *core.Context, l launched) error {
		state.phase = flying
		return nil
	})).After("core.charge")

	// Update presentation and reset the cycle after signal reactions finish.
	g.Schedule().Tick.Complete.Add(func(ctx *core.Context) error {
		if state.flash > 0 {
			state.flash--
		}
		if err := state.injector.SetComponent(ctx.World, barSprite(state.flashColor())); err != nil {
			return err
		}

		size := coreBase + state.charge*chargeStep
		fill := runningColor
		switch state.phase {
		case countdown:

			if (ctx.Tick/ticksPerHalfSecond)%2 == 0 {
				fill = countdownOn
			} else {
				fill = countdownOff
			}
		case flying:
			fill = chargedColor
			if err := state.core.Update(ctx.World, func(t *core.Transform) { t.Position.Y -= flightSpeed }); err != nil {
				return err
			}
		}
		if err := state.core.SetComponent(ctx.World, coreSprite(float64(size), fill)); err != nil {
			return err
		}

		transform, _ := state.core.Component[core.Transform](ctx.World)
		if state.phase == flying && transform.Position.Y < -float64(size) {
			state.phase = charging
			state.charge = 0
			if err := state.core.SetComponent(ctx.World, core.Transform{Position: geom.Vector2{X: coreX, Y: coreY}}); err != nil {
				return err
			}
			return state.countdown.Update(ctx.World, func(t *gametime.Timer) { t.Restart(); t.Running = false })
		}
		return nil
	})

	// Frame readers observe signals independently of tick readers.
	g.Schedule().Frame.Present.Add(func(ctx *core.Context) error {
		if err := chargedFrame.Consume(ctx, func(_ *core.Context, _ coreCharged) error {
			panel.Message("CORE CHARGED - arming launch countdown")
			return nil
		}); err != nil {
			return err
		}
		return launchedFrame.Consume(ctx, func(_ *core.Context, event launched) error {
			panel.Message(fmt.Sprintf("LAUNCHED on tick %d", event.tick))
			return nil
		})
	})

	runner := ebitrun.New(ebitrun.WithDebugOverlay())

	runner.Run(g)
	return nil
}

type sequence struct {
	phase      phase
	charge     int
	flash      int
	injections int

	injector  core.Entity
	countdown core.Entity
	core      core.Entity
}

func (s *sequence) flashColor() *color.RGBA {
	if s.flash > 0 {
		return flashColor
	}
	return runningColor
}

func barSprite(fill *color.RGBA) primitive.Rectangle {
	return primitive.Rectangle{
		Size:  geom.Vector2{X: injectorW, Y: injectorH},
		Style: sprite.Style{Color: fill},
	}
}

func coreSprite(size float64, fill *color.RGBA) primitive.Rectangle {
	return primitive.Rectangle{Size: geom.Vector2{X: size, Y: size},
		Style: sprite.Style{Color: fill}}
}
