// Package animation provides state-based sprite animation and playback signals.
package animation

import (
	"fmt"
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/signal"
)

// primaryTrack is the index of the track that drives state-level events and
// transitions; the other tracks only resolve their own frame at a boundary.
const primaryTrack = 0

// SystemName is the registered name of [Animate].
const SystemName = "animation"

// Animate advances [Animator] components and emits playback signals.
//
// Games created by [github.com/Leonard-Atorough/castrum.New] register it in
// Tick.Update. When an animator exists, the world must provide [Sets]
// and [signal.Hub] resources.
func Animate(ctx *core.Context) error {
	animators := core.NewQuery1[Animator](ctx.World)
	if _, _, ok := animators.First(); !ok {
		return nil
	}
	animations, err := ctx.World.Resource[Sets]()
	if err != nil {
		return fmt.Errorf("castrum: animation: Animate: %w; register animation sets with World.InsertResource", err)
	}
	hub, err := ctx.World.Resource[*signal.Hub]()
	if err != nil {
		return fmt.Errorf("castrum: animation: Animate: %w; provide *signal.Hub to the world, typically signal.NewHub() through World.Provide, or construct the game with castrum.New", err)
	}

	dt := ctx.DeltaTime.Seconds()
	for e, row := range animators.Execute() {
		animator := row.A
		if err := animator.Validate(); err != nil {
			return fmt.Errorf("castrum: animation: Animate: entity %d: %w", e.ID(), err)
		}
		set, ok := animations.Get(animator.Set)
		if !ok {
			return fmt.Errorf("castrum: animation: Animate: entity %d: unknown set %q", e.ID(), animator.Set)
		}

		started := animator.current == "" || animator.State != animator.current
		if started {
			if err := animator.start(set, animator.State); err != nil {
				return fmt.Errorf("castrum: animation: Animate: entity %d: %w", e.ID(), err)
			}
			hub.Emit(Started{Entity: e, Tick: ctx.Tick, State: animator.current})
		}
		if animator.Paused || animator.finished {
			continue
		}
		state, ok := set.States[animator.current]
		if !ok {
			return fmt.Errorf("castrum: animation: Animate: entity %d: set %q has no state %q", e.ID(), animator.Set, animator.current)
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
				return fmt.Errorf("castrum: animation: Animate: entity %d: frame advance %v is not representable", e.ID(), advance)
			}
			crossed := int(advance)
			if crossed > math.MaxInt-track.frame {
				return fmt.Errorf("castrum: animation: Animate: entity %d: frame advance %v overflows the current frame", e.ID(), advance)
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
						return fmt.Errorf("castrum: animation: Animate: entity %d: %w", e.ID(), err)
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
	return nil
}
