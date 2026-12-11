// Package gametime is the home of the engine's time work: the fixed loop's
// state as the [Simulation] resource and countdowns as [Timer] components.
//
// [NewTimerSystem] advances timers on fixed ticks, records completions in
// CompletedOn, and emits one [Completed] signal per completion
// tick. It does not remove timers. See simulation.go for the simulation
// time resource.
package gametime

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/signal"
)

// Timer tracks a countdown on an entity. [NewSystem] advances it on fixed
// ticks.
//
// An entity can hold only one [Timer]. Give each timer its own entity to track
// multiple timers for one actor.
type Timer struct {
	// Duration is the length of each interval and must be positive.
	Duration time.Duration
	// Elapsed is the time accumulated in the current interval.
	Elapsed time.Duration
	// Repeating starts a new interval after each completion and carries over
	// excess elapsed time. Otherwise, the timer stops at Duration.
	Repeating bool
	// Running controls whether elapsed time accumulates. Setting it false
	// pauses an unfinished timer; restart a completed one-shot with
	// [Timer.Restart].
	Running bool
	// CompletedOn is the fixed tick of the most recent completion. Zero means
	// no completion has been recorded because game ticks start at one.
	// [Timer.Restart] clears it.
	CompletedOn uint64
	// Group adds the timer to a named group, which can be paused or scaled
	// independently of other groups.
	Group string
}

// NewTimer returns a running timer with the given duration and repeat setting.
// [Timer.Validate] rejects a non-positive duration when the timer enters
// storage.
func NewTimer(duration time.Duration, repeating bool) Timer {
	return Timer{
		Duration:  duration,
		Repeating: repeating,
		Running:   true,
	}
}

// Validate reports an error if Duration is non-positive or Elapsed is
// negative.
func (t Timer) Validate() error {
	if t.Duration <= 0 {
		return fmt.Errorf("castrum: gametime: Timer.Validate: timer duration must be positive, got %v", t.Duration)
	}
	if t.Elapsed < 0 {
		return fmt.Errorf("castrum: gametime: Timer.Validate: timer elapsed time must not be negative, got %v", t.Elapsed)
	}
	return nil
}

// Restart clears Elapsed and CompletedOn, then marks the timer as Running.
// To restart a timer stored on an entity, call it inside [core.Entity.Update].
func (t *Timer) Restart() {
	t.Elapsed = 0
	t.Running = true
	t.CompletedOn = 0
}

// JustCompleted reports whether the timer's most recent completion occurred
// on tick. Pass [core.Context.Tick] to detect a completion during the current
// fixed update.
func (t Timer) JustCompleted(tick uint64) bool {
	return t.CompletedOn == tick
}

// HasCompleted reports whether a one-shot timer has completed. It remains
// true until [Timer.Restart]. It always returns false for repeating timers;
// use [Timer.JustCompleted] to observe each completion.
func (t Timer) HasCompleted() bool {
	return !t.Repeating && t.CompletedOn != 0
}

// Completed is the signal the timer system emits when a [Timer] completes
// an interval. The system emits one signal per completion tick: a
// repeating timer that finishes several intervals in one slow tick records
// one completion and emits one signal. Tick equals CompletedOn in [Timer].
type Completed struct {
	// Entity is the entity whose Timer completed.
	Entity core.Entity
	// Tick is the fixed tick of the completion.
	Tick uint64
}

// groupState holds the pause and scale state for a timer group.
type groupState struct {
	paused bool
	scale  float64
}

// Groups manages the pause and scale state for named timer groups. Groups is
// stored as a resource in the world and membership lives on [Timer.Group].
// Timers without a group are ungrouped and not affected by any group's pause or
// scale settings.
//
// Groups are safe under the single-threaded context of the game loop.
type Groups struct {
	groups map[string]*groupState
}

// NewGroups creates and returns a new Groups instance with no initial groups.
func NewGroups() *Groups {
	return &Groups{
		groups: make(map[string]*groupState),
	}
}

// jsonGroup is the wire form of one timer group.
type jsonGroup struct {
	Name   string  `json:"name"`
	Paused bool    `json:"paused"`
	Scale  float64 `json:"scale"`
}

// MarshalJSON projects the groups as a list ordered by name, so the wire
// form is deterministic.
func (g *Groups) MarshalJSON() ([]byte, error) {
	out := make([]jsonGroup, 0, len(g.groups))
	for _, name := range slices.Sorted(maps.Keys(g.groups)) {
		gs := g.groups[name]
		out = append(out, jsonGroup{Name: name, Paused: gs.paused, Scale: gs.scale})
	}
	return json.Marshal(out)
}

// UnmarshalJSON replaces the groups from their wire form. It validates
// names and scales before applying anything.
func (g *Groups) UnmarshalJSON(data []byte) error {
	var in []jsonGroup
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("castrum: gametime: Groups.UnmarshalJSON: timer groups: %w", err)
	}
	groups := make(map[string]*groupState, len(in))
	for _, jg := range in {
		if jg.Name == "" {
			return fmt.Errorf("castrum: gametime: Groups.UnmarshalJSON: timer groups: group name must not be empty")
		}
		if jg.Scale <= 0 {
			return fmt.Errorf("castrum: gametime: Groups.UnmarshalJSON: timer groups: group %q scale %v, want > 0", jg.Name, jg.Scale)
		}
		groups[jg.Name] = &groupState{paused: jg.Paused, scale: jg.Scale}
	}
	g.groups = groups
	return nil
}

func (g *Groups) write(name string) *groupState {
	if gs, ok := g.groups[name]; ok {
		return gs
	}
	gs := &groupState{
		paused: false,
		scale:  1.0,
	}
	g.groups[name] = gs
	return gs
}

// Pause stops the named group's timers from advancing. Pausing an unknown
// group creates it paused.
func (g *Groups) Pause(name string) {
	g.write(name).paused = true
}

// Resume allows the named group's timers to advance. Resuming an unknown
// group creates it unpaused.
func (g *Groups) Resume(name string) {
	g.write(name).paused = false
}

// Paused reports whether the named timer group is currently paused. Unknown
// groups are considered unpaused.
func (g *Groups) Paused(name string) bool {
	s, ok := g.groups[name]
	if !ok {
		return false
	}
	return s.paused
}

// Scale returns the current time scale for the named timer group. Unknown
// groups are considered to have a scale of 1.0.
func (g *Groups) Scale(name string) float64 {
	s, ok := g.groups[name]
	if !ok {
		return 1.0
	}
	return s.scale
}

// SetScale sets the named group's time scale, the multiplier applied to the
// tick time its timers accumulate. It returns an error for an empty name or
// a scale that is not a positive finite number; use Pause to stop a group.
func (g *Groups) SetScale(name string, scale float64) error {
	if name == "" {
		return fmt.Errorf("castrum: gametime: Groups.SetScale: timer group name cannot be empty")
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return fmt.Errorf("castrum: gametime: Groups.SetScale: timer group scale must be finite, got %v", scale)
	}
	if scale <= 0 {
		return fmt.Errorf("castrum: gametime: Groups.SetScale: timer group scale must be positive, got %v; use Pause to stop the group", scale)
	}

	g.write(name).scale = scale
	return nil
}

// TimerSystemName is the name used to register the timer system in Tick.Prepare.
const TimerSystemName = "engine.timer"

// NewTimerSystem returns the fixed-tick system that advances running
// [Timer] components, records completions in CompletedOn, and
// emits one [Completed] signal per completion.
//
// The game constructor registers this system under [TimerSystemName] for
// every game: timers are declared by component presence, so the system is
// always on and costs an empty query when no timers exist.
func NewTimerSystem() core.SystemFunc {
	s := &timerSystem{}
	return s.Update
}

type timerSystem struct {
	timers *core.Query1[Timer]
	groups *Groups
	hub    *signal.Hub
}

func (s *timerSystem) Update(ctx *core.Context) error {
	if s.timers == nil {
		s.timers = core.NewQuery1[Timer](ctx.World)
	}
	if s.groups == nil {
		groups, err := ctx.World.Resource[*Groups]()
		if err != nil {
			return fmt.Errorf("castrum: gametime: timerSystem.Update: timer system: resolve timer groups: %w; provide *gametime.Groups to the world, typically gametime.NewGroups() through World.Provide", err)
		}
		s.groups = groups
	}
	if s.hub == nil {
		hub, err := ctx.World.Resource[*signal.Hub]()
		if err != nil {
			return fmt.Errorf("castrum: gametime: timerSystem.Update: timer system: resolve signal hub: %w; provide *signal.Hub to the world, typically signal.NewHub() through World.Provide, or construct the game with castrum.New", err)
		}
		s.hub = hub
	}

	var groupErr error
	for e, row := range s.timers.Execute() {
		if groupErr != nil {
			break
		}
		t := row.A
		if t.HasCompleted() {
			t.Running = false
			continue
		}
		if !t.Running {
			continue
		}

		dt := ctx.DeltaTime
		if t.Group != "" {
			if s.groups.Paused(t.Group) {
				continue
			}

			scale := s.groups.Scale(t.Group)
			if scale != 1 {
				contribution := float64(dt) * scale
				if math.IsNaN(contribution) || math.IsInf(contribution, 0) ||
					contribution >= -float64(math.MinInt64) || contribution < float64(math.MinInt64) {
					groupErr = fmt.Errorf("castrum: gametime: timerSystem.Update: timer group %q scale %v: tick contribution %v is not representable",
						t.Group, scale, contribution)
					continue
				}
				dt = time.Duration(contribution)
			}
		}

		if dt >= t.Duration-t.Elapsed {
			t.CompletedOn = ctx.Tick
			if t.Repeating {
				// Reduce before adding so valid completions cannot overflow.
				elapsed, step := t.Elapsed%t.Duration, dt%t.Duration
				if step >= t.Duration-elapsed {
					t.Elapsed = step - (t.Duration - elapsed)
				} else {
					t.Elapsed = elapsed + step
					if t.Elapsed < 0 {
						t.Elapsed += t.Duration
					}
				}
			} else {
				t.Elapsed = t.Duration
				t.Running = false
			}
		} else {
			t.Elapsed += dt
		}
		if t.CompletedOn == ctx.Tick {
			s.hub.Emit(Completed{Entity: e, Tick: ctx.Tick})
		}
	}
	return groupErr
}
