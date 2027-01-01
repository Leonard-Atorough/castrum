// Command state-audio demonstrates a state machine driving music and mixer behavior.
// Run with go run .
package main

import (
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
	run()
}

func run() {
	g, _ := newGame()
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
}

func newGame() (*castrum.Game, *state.Machine[mode]) {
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
		panic(err)
	}
	musicEntity := g.World().NewEntity(music)

	// State hooks swap loops, fire stings, and duck the music bus.
	machine.OnEnter(explore, core.SystemFunc(func(ctx *core.Context) {
		mixer := core.Must(ctx.World.Resource[*audio.Mixer]())
		if err := mixer.Fade(musicBus, 1, duckOver); err != nil {
			panic(err)
		}
		swapSource(ctx.World, musicEntity, audioassets.Stage1)
	}))
	machine.OnEnter(combat, core.SystemFunc(func(ctx *core.Context) {
		if _, err := audio.OneShot(ctx.World, audio.Track(audioassets.Hit00), audio.Settings{
			Volume: 1, Pause: audio.PauseContinues,
		}); err != nil {
			panic(err)
		}
		mixer := core.Must(ctx.World.Resource[*audio.Mixer]())
		if err := mixer.Fade(musicBus, combatDuck, duckOver); err != nil {
			panic(err)
		}
		swapSource(ctx.World, musicEntity, audioassets.BossFight)
	}))

	panel := core.Must(g.World().Resource[*debug.Panel]())
	panel.Status("controls", "SPACE: toggle explore/combat   music changes with the mode")
	g.Schedule().Frame.Prepare.Add(controls(machine))
	g.Schedule().Frame.Present.Add(readout(machine, musicEntity))
	return g, machine
}

func controls(machine *state.Machine[mode]) core.SystemFunc {
	return func(ctx *core.Context) {
		current := core.Must(ctx.World.Resource[*input.Snapshot]())
		if !current.KeyPressed(input.KeySpace) {
			return
		}
		next := explore
		if machine.Is(explore) {
			next = combat
		}
		if err := machine.Request(next); err != nil {
			panic(err)
		}
	}
}

func readout(machine *state.Machine[mode], music core.Entity) core.SystemFunc {
	return func(ctx *core.Context) {
		p := core.Must(music.Component[audio.Player](ctx.World))
		panel := core.Must(ctx.World.Resource[*debug.Panel]())
		panel.Status("mode", "mode: "+string(machine.Current()))
		panel.Status("music", "music: "+string(p.Current()))
	}
}

func swapSource(world *core.World, music core.Entity, track asset.ID) {
	music.Update(world, func(p *audio.Player) {
		if p.Current() != track {
			p.SetSource(audio.Track(track))
		}
	})
}
