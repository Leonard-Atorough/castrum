package audio

import (
	"log/slog"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/signal"
)

// Finished is the signal the audio system emits on the update that observes
// a track finishing. [Player.Completed] reports when the player has no next
// track. A [LoopTrack] play does not finish.
//
// The game reconciles audio in Frame.Present when a controller is attached.
// Read Finished after [SystemName] in that stage before the frame window
// closes, or poll [Player.Completed] when the exact frame does not matter.
type Finished struct {
	// Entity is the entity whose play finished. A [OneShot]'s entity is
	// destroyed on the same update, so its ID identifies the play only.
	Entity core.Entity
	// Tick is the fixed tick of the update that observed the finish.
	Tick uint64
	// Audio is the asset ID of the finished track.
	Audio asset.ID
}

// Playback is the resolved state that a [Controller] applies to a play.
// [NewAudioSystem] derives it from a [Player], a [Mixer], and optionally a [Listener].
type Playback struct {
	// Playing reports whether playback should advance. False holds its position.
	Playing bool
	// Restart requests a fresh player from the beginning. The audio system
	// sets it on the first sync, a track selection change, or
	// [Player.Restart].
	Restart bool
	// Volume is the final mix, including spatial attenuation, in [0, 1].
	// Zero is silence: runtime fade targets are safe here.
	Volume float64
	// Rate is the resolved playback multiplier; 1 is the normal rate.
	Rate float64
	// Loop is LoopTrack to repeat this track, or LoopNone to play it once.
	// Sequence repetition is managed by the audio system.
	Loop LoopMode
	// Load selects eager decode or per-play streaming.
	Load LoadMode
	// Balance is the resolved channel attenuation, from -1 (left) to 1
	// (right), independent of Volume.
	Balance float64
}

func fold(s Player, mixer *Mixer) Playback {
	loop := LoopNone
	if s.Settings.Loop == LoopTrack {
		loop = LoopTrack
	}
	volume := s.Settings.Volume * mixer.MasterVolume() * mixer.BusVolume(s.Settings.Bus)
	if mixer.MasterMuted() || mixer.BusMuted(s.Settings.Bus) {
		volume = 0
	}
	return Playback{
		Playing: !s.Paused && !mixer.busLocallyPaused(s.Settings.Bus) && (!mixer.AllPaused() || s.Settings.Pause == PauseContinues),
		Volume:  volume,
		Rate:    resolveMultiplier(s.Settings.PlaybackMultiplier),
		Loop:    loop,
		Load:    s.Settings.Load,
		Balance: s.Settings.Balance,
	}
}

func resolveMultiplier(multiplier float64) float64 {
	if multiplier == 0 {
		return 1
	}
	return multiplier
}

// Controller applies resolved [Playback] state to backend players. Runners
// implement it and attach it to the game's [Backend].
type Controller interface {
	// Sync applies want to the play for entityID and source. live reports
	// whether the play has not finished: a paused play is live, while a
	// finished [LoopNone] play is not.
	//
	// A finished play must not resume merely because want.Playing is true;
	// want.Restart requests an explicit restart.
	Sync(entityID core.EntityID, source asset.ID, want Playback) (live bool, err error)

	// Sweep releases plays for entities not passed to Sync since the previous
	// sweep. The audio system calls it after each reconciliation pass, even
	// when a Sync call failed.
	Sweep() error
}

type audioSystem struct {
	players  *core.Query1[Player]
	oneshots *core.Query2[Player, oneshot]
}

// NewAudioSystem returns a system that advances mixer fades and reconciles
// players. The game registers it in Frame.Present under [SystemName].
//
// The world must provide a *[Mixer]. If a [Backend] has an attached
// controller, the world must also provide a *[signal.Hub]; invalid players
// panic. Without a controller, the system advances fades but does not
// reconcile players or emit [Finished].
//
// Mixer, spatial, and controller errors are logged. On a spatial error, the
// system asks the controller to hold the affected play. A failed sync is
// retried on a later pass.
func NewAudioSystem() core.System {
	return &audioSystem{}
}

func (s *audioSystem) Init(w *core.World) {
	s.players = core.NewQuery1[Player](w)
	s.oneshots = core.NewQuery2[Player, oneshot](w)
}

func (s *audioSystem) Run(ctx *core.Context) {
	mixer := core.Must(ctx.World.Resource[*Mixer]())
	backend, ok := ctx.World.Resource[*Backend]()
	if !ok || backend.Controller() == nil {
		// No runner attached yet: advance fades only.
		if err := mixer.update(ctx.DeltaTime); err != nil {
			slog.Warn("audio: mixer update failed", "error", errs.Wrap("audio", "audioSystem.Run", err))
		}
		return
	}
	controller := backend.Controller()
	hub := core.Must(ctx.World.Resource[*signal.Hub]())

	if err := mixer.update(ctx.DeltaTime); err != nil {
		slog.Warn("audio: mixer update failed", "error", errs.Wrap("audio", "audioSystem.Run", err))
	}

	spatial := spatialPass{ctx: ctx}

	var done []core.Entity
	for e, row := range s.players.Execute() {
		p := row.A
		if err := p.Validate(); err != nil {
			panic(errs.Wrapf("audio", "audioSystem.Run", err, "entity %d", e.ID()))
		}
		audio := p.Source.At(p.Index)

		restart := !p.synced || p.restartPending ||
			p.syncedIndex != p.Index ||
			p.syncedAudio != audio

		want := fold(*p, mixer)
		if err := spatial.apply(e, p.Settings, &want); err != nil {
			// Backend/spatial failures are runtime, not misuse: report and
			// hold the play instead of halting the stage.
			slog.Warn("audio: spatial resolve failed, holding play", "error", errs.Wrapf("audio", "audioSystem.Run", err, "entity %d", e.ID()))
			want.Playing = false
			want.Restart = false
			if _, err := controller.Sync(e.ID(), audio, want); err != nil {
				slog.Warn("audio: backend sync failed", "error", errs.Wrapf("audio", "audioSystem.Run", err, "entity %d", e.ID()))
			}
			continue
		}
		want.Restart = restart
		live, err := controller.Sync(e.ID(), audio, want)
		if err != nil {
			slog.Warn("audio: backend sync failed", "error", errs.Wrapf("audio", "audioSystem.Run", err, "entity %d", e.ID()))
			continue
		}

		if restart {
			p.completed = false
			p.synced = true
			p.restartPending = false
			p.syncedIndex = p.Index
			p.syncedAudio = audio
		}
		if !live && p.Settings.Loop != LoopTrack && !p.completed {
			p.completed = true
			hub.Emit(Finished{Entity: e, Tick: ctx.Tick, Audio: audio})
			if p.Index+1 < p.Source.Len() || p.Settings.Loop == LoopAll {
				p.Next()
				p.completed = false
			}
		}
	}

	for e, row := range s.oneshots.Execute() {
		p := row.A
		if !p.completed {
			continue
		}
		done = append(done, e)
	}
	for _, entity := range done {
		if ctx.World.HasEntity(entity) {
			ctx.World.DestroyEntity(entity)
		}
	}

	if err := controller.Sweep(); err != nil {
		slog.Warn("audio: backend sweep failed", "error", errs.Wrap("audio", "audioSystem.Run", err))
	}
}
