// Command playback demonstrates a persistent music player with live controls.
//
// Run from this directory:
//
//	go run .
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
)

const volumeSpeed = 0.5

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(
		castrum.WithTitle("castrum - audio playback"),
		castrum.WithFilesystem(audioassets.Files),
	)
	music, err := audio.NewPlayer(audio.Track(audioassets.StageSelect), audio.Settings{
		Volume: 1, Load: audio.LoadStream, Loop: audio.LoopTrack,
	})
	if err != nil {
		return err
	}
	musicEntity, err := g.World().NewEntity(music)
	if err != nil {
		return err
	}
	panel := g.World().MustResource[*debug.Panel]()
	panel.Status("controls", "P: pause/resume   R: restart   UP/DOWN: volume")
	if err := g.AddSystem(core.PhaseFrame, "music controls", controls(musicEntity, panel)); err != nil {
		return err
	}
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func controls(music core.Entity, panel *debug.Panel) core.SystemFunc {
	return func(ctx *core.Context) error {
		current := ctx.World.MustResource[*input.Snapshot]()
		if current.KeyPressed(input.KeyP) || current.KeyPressed(input.KeyR) {
			if err := music.Update(ctx.World, func(p *audio.Player) {
				if current.KeyPressed(input.KeyP) {
					p.Paused = !p.Paused
				} else {
					p.Restart()
				}
			}); err != nil {
				return err
			}
		}
		if err := music.Update(ctx.World, func(p *audio.Player) {
			step := volumeSpeed * ctx.DeltaTime.Seconds()
			if current.KeyHeld(input.KeyArrowUp) {
				p.Settings.Volume += step
			}
			if current.KeyHeld(input.KeyArrowDown) {
				p.Settings.Volume -= step
			}
			p.Settings.Volume = min(max(p.Settings.Volume, 0), 1)
			panel.Status("player", fmt.Sprintf("%s   volume %3.0f%%   paused: %t",
				p.Current(), p.Settings.Volume*100, p.Paused))
		}); err != nil {
			return err
		}
		return nil
	}
}
