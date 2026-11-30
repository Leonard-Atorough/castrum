// Command state-audio demonstrates music driven by a state machine: state
// hooks swap the source and fire stings, and the mixer ducks the music bus.
//
// Run from this directory:
//
//	go run .
package main

import (
	"fmt"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/state"
)

type mode string

const (
	explore mode = "explore"
	combat  mode = "combat"
)

const (
	musicBus   = audio.BusName("music")
	duckOver   = 2 * time.Second
	combatDuck = 0.4
)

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

func newGame() (*castrum.Game, *state.Machine[mode], error) {
	machine := state.New[mode]().WithInitial(explore)
	g := castrum.New(
		castrum.WithTitle("castrum - state driven audio"),
		castrum.WithFilesystem(audioassets.Files),
		castrum.WithState(machine),
	)
	music, err := audio.NewPlayer(audio.Track(audioassets.Stage1), audio.Settings{
		Volume: 1, Load: audio.LoadStream, Loop: audio.LoopTrack, Bus: musicBus,
	})
	if err != nil {
		return nil, nil, err
	}
	musicEntity, err := g.World().NewEntity(music)
	if err != nil {
		return nil, nil, err
	}

	// State hooks own the audio response: entering combat fires a sting,
	// ducks the bus, and swaps the loop; returning to explore restores it.
	machine.OnEnter(explore, func(ctx *core.Context) error {
		mixer := ctx.World.MustResource[*audio.Mixer]()
		if err := mixer.Fade(musicBus, 1, duckOver); err != nil {
			return err
		}
		return swapSource(ctx.World, musicEntity, audioassets.Stage1)
	})
	machine.OnEnter(combat, func(ctx *core.Context) error {
		if _, err := audio.OneShot(ctx.World, audio.Track(audioassets.Hit00), audio.Settings{
			Volume: 1, Pause: audio.PauseContinues,
		}); err != nil {
			return err
		}
		mixer := ctx.World.MustResource[*audio.Mixer]()
		if err := mixer.Fade(musicBus, combatDuck, duckOver); err != nil {
			return err
		}
		return swapSource(ctx.World, musicEntity, audioassets.BossFight)
	})

	panel := g.World().MustResource[*debug.Panel]()
	panel.Status("controls", "SPACE: toggle explore/combat   music changes with the mode")
	if err := g.AddSystem(core.PhaseFrame, "request mode", controls(machine)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFrame, "show mode", readout(machine, musicEntity)); err != nil {
		return nil, nil, err
	}
	return g, machine, nil
}

func controls(machine *state.Machine[mode]) core.SystemFunc {
	return func(ctx *core.Context) error {
		current := ctx.World.MustResource[*input.Snapshot]()
		if !current.KeyPressed(input.KeySpace) {
			return nil
		}
		if machine.Is(explore) {
			return machine.Request(combat)
		}
		return machine.Request(explore)
	}
}

func readout(machine *state.Machine[mode], music core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		p, ok := music.Component[audio.Player](ctx.World)
		if !ok {
			return fmt.Errorf("player component is missing")
		}
		panel := ctx.World.MustResource[*debug.Panel]()
		panel.Status("mode", "mode: "+string(machine.Current()))
		panel.Status("music", "music: "+string(p.Current()))
		return nil
	}
}

func swapSource(world *core.World, music core.Entity, track asset.ID) error {
	return music.Update(world, func(p *audio.Player) {
		if p.Current() != track {
			p.SetSource(audio.Track(track))
		}
	})
}
