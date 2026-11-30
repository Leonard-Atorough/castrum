// Command oneshot demonstrates fire-and-forget effects with OneShot.
//
// Run from this directory:
//
//	go run .
package main

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/signal"
)

var stings = []asset.ID{audioassets.Hit00, audioassets.Hit01, audioassets.Hit02}

type demonstration struct {
	fired    int
	finished int
	lastTick uint64
	next     int
}

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum - one-shots"),
		castrum.WithFilesystem(audioassets.Files),
	)
	d := &demonstration{}
	panel := g.World().MustResource[*debug.Panel]()
	panel.Status("controls", "SPACE: fire a sting (tap it repeatedly to overlap plays)")
	if err := g.AddSystem(core.PhaseFrame, "fire stings", d.fire); err != nil {
		return err
	}
	hub := g.World().MustResource[*signal.Hub]()
	// One-shot entities are destroyed on the same update the finish is
	// observed, so the signal is the durable record of the play.
	if err := g.AddSystem(core.PhasePostFrame, "observe finishes", hub.Consumer(
		func(ctx *core.Context, event audio.Finished) error {
			d.finished++
			d.lastTick = event.Tick
			panel.Status("finished", fmt.Sprintf("finished: %d   last on tick %d", d.finished, d.lastTick))
			return nil
		},
	)); err != nil {
		return err
	}
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func (d *demonstration) fire(ctx *core.Context) error {
	current := ctx.World.MustResource[*input.Snapshot]()
	if !current.KeyPressed(input.KeySpace) {
		return nil
	}
	if _, err := audio.OneShot(ctx.World, audio.Track(stings[d.next]), audio.DefaultSettings()); err != nil {
		return err
	}
	d.fired++
	d.next = (d.next + 1) % len(stings)
	panel := ctx.World.MustResource[*debug.Panel]()
	panel.Status("fired", fmt.Sprintf("fired: %d", d.fired))
	return nil
}
