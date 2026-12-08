// Command playlist demonstrates track selection, sequence looping, and source changes.
// Run with go run .
package main

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/signal"
)

type demonstration struct {
	entity      core.Entity
	completions int
	last        string
}

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g, _, err := newGame()
	if err != nil {
		return err
	}
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func newGame() (*castrum.Game, *demonstration, error) {
	g := castrum.New(
		castrum.WithTitle("castrum - playlist"),
		castrum.WithFilesystem(audioassets.Files),
	)
	player, err := audio.NewPlayer(
		audio.Tracks(audioassets.Stage1, audioassets.Stage2, audioassets.BossFight, audioassets.StageSelect),
		audio.Settings{Volume: 1, Loop: audio.LoopAll},
	)
	if err != nil {
		return nil, nil, err
	}
	entity, err := g.World().NewEntity(player)
	if err != nil {
		return nil, nil, err
	}
	d := &demonstration{entity: entity}
	panel := g.World().MustResource[*debug.Panel]()
	panel.Status("controls", "N: next   P: previous   R: repeat   S: swap to the encore set")
	g.Schedule().Frame.Prepare.Add(d.controls)
	hub := g.World().MustResource[*signal.Hub]()
	present := g.Schedule().Frame.Present
	present.Add(
		hub.Consumer(
			func(_ *core.Context, event audio.Finished) error {
				d.completions++
				d.last = string(event.Audio)
				return nil
			},
		),
		d.readout,
	)
	return g, d, nil
}

func (d *demonstration) controls(ctx *core.Context) error {
	current := ctx.World.MustResource[*input.Snapshot]()
	if !current.KeyPressed(input.KeyN) && !current.KeyPressed(input.KeyP) &&
		!current.KeyPressed(input.KeyR) && !current.KeyPressed(input.KeyS) {
		return nil
	}
	return d.entity.Update(ctx.World, func(p *audio.Player) {
		switch {
		case current.KeyPressed(input.KeyN):
			p.Next()
		case current.KeyPressed(input.KeyP):
			p.Prev()
		case current.KeyPressed(input.KeyR):
			if p.Settings.Loop == audio.LoopNone {
				p.Settings.Loop = audio.LoopAll
			} else {
				p.Settings.Loop = audio.LoopNone
			}
		case current.KeyPressed(input.KeyS):
			// The selected track keeps playing on the new source.
			p.SetSource(audio.Tracks(p.Current(), audioassets.StageSelect))
		}
	})
}

func (d *demonstration) readout(ctx *core.Context) error {
	p, ok := d.entity.Component[audio.Player](ctx.World)
	if !ok {
		return fmt.Errorf("player component is missing")
	}
	repeat := "off"
	if p.Settings.Loop == audio.LoopAll {
		repeat = "all"
	}
	panel := ctx.World.MustResource[*debug.Panel]()
	panel.Status("playlist", fmt.Sprintf("%s   repeat: %s   exhausted: %t",
		p.Current(), repeat, p.Completed()))
	panel.Status("completed", fmt.Sprintf("completed tracks: %d", d.completions))
	return nil
}
