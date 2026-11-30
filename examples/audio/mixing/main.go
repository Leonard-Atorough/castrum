// Command mixing demonstrates mixer buses, fades, pause policies, and
// per-player balance.
//
// Run from this directory:
//
//	go run .
package main

import (
	"fmt"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
	"github.com/Leonard-Atorough/castrum/input"
)

const (
	musicBus   = audio.BusName("music")
	volumeAdj  = 0.5
	balanceAdj = 0.5
	fadeOver   = 3 * time.Second
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum - audio mixing"),
		castrum.WithFilesystem(audioassets.Files),
	)
	music, err := audio.NewPlayer(audio.Track(audioassets.StageSelect), audio.Settings{
		Volume: 1, Load: audio.LoadStream, Loop: audio.LoopTrack,
		Bus: musicBus, Pause: audio.PauseHolds,
	})
	if err != nil {
		return err
	}
	musicEntity, err := g.World().NewEntity(music)
	if err != nil {
		return err
	}
	panel := g.World().MustResource[*debug.Panel]()
	panel.Status("controls", "UP/DOWN: master   LEFT/RIGHT: music bus   Q/A: balance   F: fade music   ENTER: global pause   SPACE: effect (plays through pause)")
	if err := g.AddSystem(core.PhaseFrame, "mixer controls", controls(
		g.World().MustResource[*audio.Mixer](), musicEntity,
	)); err != nil {
		return err
	}
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func controls(mixer *audio.Mixer, music core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		current := ctx.World.MustResource[*input.Snapshot]()
		step := volumeAdj * ctx.DeltaTime.Seconds()
		switch {
		case current.KeyHeld(input.KeyArrowUp):
			mixer.SetMasterVolume(mixer.MasterVolume() + step)
		case current.KeyHeld(input.KeyArrowDown):
			mixer.SetMasterVolume(mixer.MasterVolume() - step)
		case current.KeyHeld(input.KeyArrowRight):
			mixer.SetBusVolume(musicBus, mixer.BusVolume(musicBus)+step)
		case current.KeyHeld(input.KeyArrowLeft):
			mixer.SetBusVolume(musicBus, mixer.BusVolume(musicBus)-step)
		}
		if current.KeyPressed(input.KeyEnter) {
			mixer.ToggleAllPaused()
		}
		if current.KeyPressed(input.KeyF) {
			// The mixer owns the fade; no per-frame game code is involved.
			target := 1.0
			if mixer.BusVolume(musicBus) > 0.5 {
				target = 0
			}
			if err := mixer.Fade(musicBus, target, fadeOver); err != nil {
				return err
			}
		}
		if current.KeyPressed(input.KeySpace) {
			// PauseContinues plays the effect through a global pause, while
			// the music holds because it opts for PauseHolds.
			if _, err := audio.OneShot(ctx.World, audio.Track(audioassets.Hit00),
				audio.Settings{Volume: 1, Pause: audio.PauseContinues}); err != nil {
				return err
			}
		}
		if err := music.Update(ctx.World, func(p *audio.Player) {
			if current.KeyHeld(input.KeyQ) {
				p.Settings.Balance += balanceAdj * ctx.DeltaTime.Seconds()
			}
			if current.KeyHeld(input.KeyA) {
				p.Settings.Balance -= balanceAdj * ctx.DeltaTime.Seconds()
			}
			p.Settings.Balance = min(max(p.Settings.Balance, -1), 1)
			panel := ctx.World.MustResource[*debug.Panel]()
			panel.Status("mixer", fmt.Sprintf("master %3.0f%%   music %3.0f%%   global pause: %t",
				mixer.MasterVolume()*100, mixer.BusVolume(musicBus)*100, mixer.AllPaused()))
			panel.Status("player", fmt.Sprintf("balance %+.1f", p.Settings.Balance))
		}); err != nil {
			return err
		}
		return nil
	}
}
