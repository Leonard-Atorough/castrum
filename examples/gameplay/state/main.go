// Command state demonstrates queued mode changes, lifecycle hooks, and signals.
package main

import (
	"fmt"
	"strings"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/signal"
	"github.com/Leonard-Atorough/castrum/state"
	"github.com/Leonard-Atorough/castrum/text"
)

type mode string

const (
	idle    mode = "idle"
	playing mode = "playing"
	done    mode = "done"
)

type demonstration struct {
	machine *state.Machine[mode]
	events  []string
}

func (d *demonstration) record(event string) {
	d.events = append(d.events, event)
	if len(d.events) > 6 {
		d.events = d.events[1:]
	}
}

func (d *demonstration) controls(ctx *core.Context) {
	actions := core.Must(ctx.World.Resource[input.Actions]())
	if actions.JustPressed("restart") {
		if err := d.machine.Restart(); err != nil {
			panic(err)
		}
		return
	}
	if actions.JustPressed("next") {
		next := idle
		switch d.machine.Current() {
		case idle:
			next = playing
		case playing:
			next = done
		case done:
			next = idle
		}
		if err := d.machine.Request(next); err != nil {
			panic(err)
		}
	}
}

func (d *demonstration) readout() string {
	pending := "none"
	if next, ok := d.machine.Pending(); ok {
		pending = string(next)
	}
	return fmt.Sprintf("SPACE: next mode   R: restart current mode\n\nCurrent: %s   Pending: %s\n\n%s",
		d.machine.Current(), pending, strings.Join(d.events, "\n"))
}

func newGame() (*castrum.Game, *demonstration) {
	d := &demonstration{machine: state.New[mode]().WithInitial(idle)}
	for _, value := range []mode{idle, playing, done} {
		d.machine.OnEnter(value, core.SystemFunc(func(*core.Context) {
			d.record("enter " + string(value))
		}))
		d.machine.OnExit(value, core.SystemFunc(func(*core.Context) {
			d.record("exit " + string(value))
		}))
	}
	g := castrum.New(
		castrum.WithTitle("castrum - queued state changes"),
		castrum.WithState(d.machine),
		castrum.WithBindings(input.Bindings{
			"next":    {input.KeyInput{Key: input.KeySpace}.Binding()},
			"restart": {input.KeyInput{Key: input.KeyR}.Binding()},
		}),
	)
	g.MainCamera().Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: 480, Y: 270}
	})
	labels := make([]core.Entity, 10)
	for line := range labels {
		labels[line] = g.World().NewEntity(
			core.Transform{Position: geom.Vector2{X: 480, Y: float64(36 + line*46)}},
			text.Text{Content: builtin.Font, Size: 22},
		)
	}
	hub := core.Must(g.World().Resource[*signal.Hub]())
	g.Schedule().Frame.Prepare.Add(
		core.SystemFunc(d.controls),
		hub.Consumer(
			func(_ *core.Context, event state.Initialized[mode]) error {
				d.record("initialized " + string(event.State))
				return nil
			},
		),
		hub.Consumer(
			func(_ *core.Context, event state.Changed[mode]) error {
				d.record(fmt.Sprintf("observed %s -> %s", event.From, event.To))
				return nil
			},
		),
		core.SystemFunc(func(ctx *core.Context) {
			lines := strings.Split(d.readout(), "\n")
			for i, label := range labels {
				content := ""
				if i < len(lines) {
					content = lines[i]
				}
				label.Update(ctx.World, func(x *text.Text) {
					x.Content = content
				})
			}
		}),
	)
	return g, d
}

func run() {
	g, _ := newGame()
	ebitrun.New(ebitrun.WithWindowSize(960, 540), ebitrun.WithLogicalSize(960, 540)).Run(g)
}

func main() {
	run()
}
