package audio

import (
	"errors"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/signal"
)

func TestSystemInitialSyncAndSelection(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Tracks("same", "same"), DefaultSettings())
	entity.Update(h.world, func(p *Player) { p.Paused = true })
	h.update()
	if got := h.lastSync(entity.ID()); got.source != "same" || !got.want.Restart || got.want.Playing {
		t.Fatalf("initial paused sync = %+v", got)
	}
	h.update()
	if got := h.lastSync(entity.ID()); got.want.Restart || got.want.Playing {
		t.Fatalf("unchanged paused sync = %+v", got)
	}
	entity.Update(h.world, func(p *Player) { p.Next() })
	h.update()
	if got := h.lastSync(entity.ID()); !got.want.Restart || got.want.Playing {
		t.Fatalf("same-asset selection = %+v", got)
	}
	h.update()
	if got := h.lastSync(entity.ID()); got.want.Restart {
		t.Fatalf("selection restarted twice: %+v", got)
	}
}

func TestSystemMixAndPause(t *testing.T) {
	h := newAudioHarness(t)
	settings := Settings{Volume: 0.8, Bus: BusName("music"), Balance: 0.25}
	held := h.spawn(Track("held"), settings)
	settings.Pause = PauseContinues
	continues := h.spawn(Track("continues"), settings)
	if err := h.mixer.SetMasterVolume(0.5); err != nil {
		t.Fatal(err)
	}
	if err := h.mixer.SetBusVolume(BusName("music"), 0.25); err != nil {
		t.Fatal(err)
	}
	h.update()
	if !h.lastSync(held.ID()).want.Playing || !h.lastSync(continues.ID()).want.Playing {
		t.Fatal("unpaused players should play")
	}
	h.mixer.PauseAll()
	h.update()
	for _, tc := range []struct {
		entity  core.Entity
		playing bool
	}{
		{held, false},
		{continues, true},
	} {
		got := h.lastSync(tc.entity.ID()).want
		if got.Playing != tc.playing || got.Volume != 0.1 || got.Rate != 1 || got.Balance != 0.25 {
			t.Errorf("playback for %d = %+v", tc.entity.ID(), got)
		}
	}
	h.mixer.SetBusPaused("music", true)
	h.update()
	if h.lastSync(continues.ID()).want.Playing {
		t.Fatal("a bus pause should hold players exempt from global pause")
	}
	h.mixer.ResumeAll()
	h.update()
	if h.lastSync(held.ID()).want.Playing || h.lastSync(continues.ID()).want.Playing {
		t.Fatal("resuming globally should preserve the bus pause")
	}
}

func TestSystemMixerMuteAndBusSelection(t *testing.T) {
	h := newAudioHarness(t)
	defaultPlayer := h.spawn(Track("default"), DefaultSettings())
	music := h.spawn(Track("music"), Settings{Volume: 1, Bus: "music"})
	if err := h.mixer.SetBusVolume("sfx", 0.25); err != nil {
		t.Fatal(err)
	}
	h.mixer.SetBusMuted("music", true)
	h.update()
	if got := h.lastSync(defaultPlayer.ID()).want; !got.Playing || got.Volume != 1 {
		t.Fatalf("default bus playback = %+v", got)
	}
	if got := h.lastSync(music.ID()).want; !got.Playing || got.Volume != 0 {
		t.Fatalf("muted bus playback = %+v", got)
	}
	h.mixer.SetBusMuted("music", false)
	h.mixer.ToggleMasterMuted()
	h.update()
	if h.lastSync(defaultPlayer.ID()).want.Volume != 0 || h.lastSync(music.ID()).want.Volume != 0 {
		t.Fatal("master mute should silence both buses")
	}
	h.mixer.ToggleMasterMuted()
	h.update()
	if h.lastSync(music.ID()).want.Volume != 1 {
		t.Fatal("unmuting should restore the bus volume")
	}
}

func TestSystemCompletionAndRestart(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Track("sound"), DefaultSettings())
	reader := h.hub.NewReader[Finished]()
	h.update()
	h.ctx.Tick = 3
	h.controller.setLive(entity.ID(), false)
	h.update()
	if !h.player(entity).Completed() {
		t.Fatal("finished player was not marked completed")
	}
	if got, ok := reader.Next(); !ok || got != (Finished{Entity: entity, Tick: 3, Audio: "sound"}) {
		t.Fatalf("completion signal = %+v, %v", got, ok)
	}
	if _, ok := reader.Next(); ok {
		t.Fatal("unexpected second completion signal")
	}
	h.update()
	if _, ok := reader.Next(); ok {
		t.Fatal("completed player emitted another signal")
	}
	entity.Update(h.world, func(p *Player) { p.Restart() })
	h.controller.setLive(entity.ID(), true)
	h.update()
	if got := h.lastSync(entity.ID()).want; !got.Restart || !got.Playing || h.player(entity).Completed() {
		t.Fatalf("restart playback = %+v, completed = %t", got, h.player(entity).Completed())
	}
}

func TestSystemSequenceModes(t *testing.T) {
	for _, mode := range []LoopMode{LoopNone, LoopAll} {
		t.Run(map[LoopMode]string{LoopNone: "once", LoopAll: "all"}[mode], func(t *testing.T) {
			h := newAudioHarness(t)
			settings := DefaultSettings()
			settings.Loop = mode
			entity := h.spawn(Tracks("a", "b"), settings)
			reader := h.hub.NewReader[Finished]()
			h.update()
			if got := h.lastSync(entity.ID()); got.source != "a" || got.want.Loop != LoopNone {
				t.Fatalf("first track = %+v", got)
			}
			h.ctx.Tick = 1
			h.controller.setLive(entity.ID(), false)
			h.update()
			if got, ok := reader.Next(); !ok || got != (Finished{Entity: entity, Tick: 1, Audio: "a"}) {
				t.Fatalf("first completion = %+v, %v", got, ok)
			}
			if _, ok := reader.Next(); ok {
				t.Fatal("unexpected extra completion")
			}
			if player := h.player(entity); player.Index != 1 || player.Completed() {
				t.Fatalf("after first track = %+v", player)
			}
			h.controller.setLive(entity.ID(), true)
			h.update()
			if got := h.lastSync(entity.ID()); got.source != "b" || !got.want.Restart || got.want.Loop != LoopNone {
				t.Fatalf("second track = %+v", got)
			}
			h.ctx.Tick = 2
			h.controller.setLive(entity.ID(), false)
			h.update()
			if got, ok := reader.Next(); !ok || got != (Finished{Entity: entity, Tick: 2, Audio: "b"}) {
				t.Fatalf("second completion = %+v, %v", got, ok)
			}
			player := h.player(entity)
			if mode == LoopNone {
				if !player.Completed() || player.Index != 1 {
					t.Fatalf("exhausted sequence = %+v", player)
				}
			} else {
				if player.Completed() || player.Index != 0 {
					t.Fatalf("wrapped sequence = %+v", player)
				}
				h.controller.setLive(entity.ID(), true)
				h.update()
				if got := h.lastSync(entity.ID()); got.source != "a" || !got.want.Restart {
					t.Fatalf("wrapped track = %+v", got)
				}
			}
		})
	}

	t.Run("track", func(t *testing.T) {
		h := newAudioHarness(t)
		settings := DefaultSettings()
		settings.Loop = LoopTrack
		entity := h.spawn(Tracks("a", "b"), settings)
		reader := h.hub.NewReader[Finished]()
		h.update()
		h.update()
		if got := h.lastSync(entity.ID()); got.source != "a" || got.want.Loop != LoopTrack || got.want.Restart {
			t.Fatalf("looping track = %+v", got)
		}
		if h.player(entity).Index != 0 {
			t.Fatal("looping track advanced")
		}
		if _, ok := reader.Next(); ok {
			t.Fatal("looping track emitted completion")
		}
	})
}

func TestSystemOneShotLifecycle(t *testing.T) {
	h := newAudioHarness(t)
	shot, err := OneShot(h.world, Tracks("a", "b"), DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	persistent := h.spawn(Track("a"), DefaultSettings())
	h.update()
	h.controller.setLive(shot.ID(), false)
	h.update()
	if !h.world.HasEntity(shot) || h.player(shot).Index != 1 {
		t.Fatal("one-shot did not advance to its second track")
	}
	h.controller.setLive(shot.ID(), true)
	h.update()
	h.controller.setLive(shot.ID(), false)
	h.update()
	if h.world.HasEntity(shot) {
		t.Fatal("finished one-shot was not destroyed")
	}
	if !h.world.HasEntity(persistent) {
		t.Fatal("completion destroyed another player")
	}
}

func TestSystemRetriesFailedSync(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Track("sound"), DefaultSettings())
	h.update()
	entity.Update(h.world, func(p *Player) { p.Restart() })
	wantErr := errors.New("sync failed")
	h.controller.err = wantErr
	if err := h.step(); !errors.Is(err, wantErr) {
		t.Fatalf("Update() = %v, want %v", err, wantErr)
	}
	if got := h.lastSync(entity.ID()).want; !got.Restart {
		t.Fatalf("failed sync did not request restart: %+v", got)
	}
	h.controller.err = nil
	h.update()
	if got := h.lastSync(entity.ID()).want; !got.Restart {
		t.Fatalf("retry lost restart: %+v", got)
	}
	h.update()
	if got := h.lastSync(entity.ID()).want; got.Restart {
		t.Fatalf("successful restart repeated: %+v", got)
	}
}

func TestSystemSetSourceContinuesPlayingTrack(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Tracks("a", "b"), DefaultSettings())
	h.update()
	entity.Update(h.world, func(p *Player) { p.SetSource(Tracks("a", "c")) })
	h.update()
	if got := h.lastSync(entity.ID()); got.want.Restart || got.source != "a" {
		t.Fatalf("same leading track = %+v, want continuation without restart", got)
	}
	h.controller.setLive(entity.ID(), false)
	h.update()
	if got := h.lastSync(entity.ID()); got.want.Restart {
		t.Fatalf("completion during continuation = %+v, want no restart while finishing", got)
	}
	h.update()
	if got := h.lastSync(entity.ID()); got.source != "c" || !got.want.Restart {
		t.Fatalf("advance after swap = %+v, want the new second track restarted", got)
	}
}

func TestSystemSetSourceRestartsOnLeadingTrackChange(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Tracks("a", "b"), DefaultSettings())
	h.update()
	entity.Update(h.world, func(p *Player) { p.SetSource(Track("b")) })
	h.update()
	if got := h.lastSync(entity.ID()); !got.want.Restart || got.source != "b" {
		t.Fatalf("leading track change = %+v, want restart on the new track", got)
	}
}

func TestSystemSetSourceRestartsAfterCompletion(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Track("a"), DefaultSettings())
	h.update()
	h.controller.setLive(entity.ID(), false)
	h.update()
	if !h.player(entity).Completed() {
		t.Fatal("test setup: player should be completed")
	}
	entity.Update(h.world, func(p *Player) { p.SetSource(Track("a")) })
	h.controller.setLive(entity.ID(), true)
	h.update()
	if got := h.lastSync(entity.ID()); !got.want.Restart || h.player(entity).Completed() {
		t.Fatalf("same source after completion = %+v, completed = %t, want restart", got, h.player(entity).Completed())
	}
}

func TestSystemFinishedFollowsReplacedHub(t *testing.T) {
	h := newAudioHarness(t)
	entity := h.spawn(Track("sound"), DefaultSettings())
	oldReader := h.hub.NewReader[Finished]()
	h.update()

	newHub := signal.NewHub()
	if err := h.world.ReplaceResource(newHub); err != nil {
		t.Fatal(err)
	}
	newReader := newHub.NewReader[Finished]()

	h.ctx.Tick = 7
	h.controller.setLive(entity.ID(), false)
	h.update()
	if got, ok := newReader.Next(); !ok || got.Entity != entity || got.Tick != 7 || got.Audio != "sound" {
		t.Fatalf("new hub Finished = %+v, %t, want entity %d tick 7 audio sound", got, ok, entity)
	}
	if _, ok := oldReader.Next(); ok {
		t.Fatal("replaced hub still received a signal")
	}
}
