package animation

import (
	"log/slog"
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/signal"
)

const primaryTrack = 0

// SystemName names the animation system in Tick.Update.
const SystemName = "animation"

type animationSystem struct {
	query *core.Query1[Animator]
}

// NewAnimationSystem returns a system that advances [Animator] components
// and emits [Started] and [Completed] signals. The game registers it in
// Tick.Update under [SystemName].
//
// When animators are present, the world must provide [Sets] and *[signal.Hub]
// resources. The system panics if either resource is missing or an animator
// is invalid. Unknown sets and states are logged and skipped.
func NewAnimationSystem() core.System {
	return &animationSystem{}
}

func (s *animationSystem) Init(w *core.World) {
	s.query = core.NewQuery1[Animator](w)
}

func (s *animationSystem) Run(ctx *core.Context) {
	if _, _, ok := s.query.First(); !ok {
		return
	}
	animations := core.Must(ctx.World.Resource[Sets]())
	hub := core.Must(ctx.World.Resource[*signal.Hub]())

	dt := ctx.DeltaTime.Seconds()
	for e, row := range s.query.Execute() {
		animator := row.A
		if err := animator.Validate(); err != nil {
			panic(errs.Wrapf("animation", "animationSystem.Run", err, "entity %d", e.ID()))
		}
		set, ok := animations.Get(animator.Set)
		if !ok {
			slog.Warn("animation: skipping animator", "error", errs.Newf("animation", "animationSystem.Run", "entity %d: unknown set %q", e.ID(), animator.Set))
			continue
		}

		started := animator.current == "" || animator.State != animator.current
		if started {
			if err := animator.start(set, animator.State); err != nil {
				slog.Warn("animation: start failed, skipping animator", "error", errs.Wrapf("animation", "animationSystem.Run", err, "entity %d state %q", e.ID(), animator.State))
				continue
			}
			hub.Emit(Started{Entity: e, Tick: ctx.Tick, State: animator.current})
		}
		if animator.Paused || animator.finished {
			continue
		}
		state, ok := set.States[animator.current]
		if !ok {
			slog.Warn("animation: skipping animator", "error", errs.Newf("animation", "animationSystem.Run", "entity %d: set %q has no state %q", e.ID(), animator.Set, animator.current))
			continue
		}
		speed := animator.Speed
		if speed == 0 {
			speed = 1
		}

		if animator.blend.duration > 0 {
			animator.blend.elapsed += speed * dt
			if animator.blend.elapsed >= animator.blend.duration {
				animator.blend = blendState{}
			}
		}

		for i := range animator.tracks {
			track := &animator.tracks[i]
			def := state.Tracks[i]
			track.elapsed += speed * dt
			frameDuration := 1.0 / def.FPS
			if track.elapsed < frameDuration {
				continue // no frame boundary crossed this tick
			}
			advance := track.elapsed / frameDuration
			if !geom.IsFinite(advance) || advance >= float64(math.MaxInt) {
				panic(errs.Newf("animation", "animationSystem.Run", "entity %d: frame advance %v is not representable", e.ID(), advance))
			}
			crossed := int(advance)
			if crossed > math.MaxInt-track.frame {
				panic(errs.Newf("animation", "animationSystem.Run", "entity %d: frame advance %v overflows the current frame", e.ID(), advance))
			}
			track.elapsed -= float64(crossed) * frameDuration

			step := crossed
			if animator.reversed {
				step = -crossed
			}
			total := track.frame + step
			length := len(def.Frames)
			if total >= 0 && total < length {
				track.frame = total
				continue
			}

			// Boundary crossed: the primary track drives state-level events.
			passes := uint64(1)
			if state.Loop == Loop && total >= length {
				passes = uint64(total / length)
			}
			if i == primaryTrack {
				hub.Emit(Completed{Entity: e, Tick: ctx.Tick, State: animator.current, Loops: passes})
				if state.Next != "" {
					if err := animator.start(set, state.Next); err != nil {
						slog.Warn("animation: transition failed, holding state", "error", errs.Wrapf("animation", "animationSystem.Run", err, "entity %d next %q", e.ID(), state.Next))
						break
					}
					hub.Emit(Started{Entity: e, Tick: ctx.Tick, State: animator.current})
					break
				}
			}

			switch state.Loop {
			case Loop:
				track.frame = ((total % length) + length) % length
			case LoopPingPong:
				if i == primaryTrack {
					animator.reversed = !animator.reversed
				}
				if length == 1 {
					track.frame = 0
				} else {
					// Reflect the virtual position into [0, length-1].
					per := 2 * (length - 1)
					m := total % per
					if m < 0 {
						m += per
					}
					track.frame = m
					if m > length-1 {
						track.frame = per - m
					}
				}
			default: // LoopOnce holds the final frame.
				track.frame = length - 1
				if i == primaryTrack {
					animator.finished = true
				}
			}
		}
	}
}
