package schedule

import (
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

type stageID int

const (
	stageStartup stageID = iota
	stageFramePrepare
	stageTickPrepare
	stageTickUpdate
	stageTickResolve
	stageTickComplete
	stageFramePresent
	stageShutdown
	stageCount
)

var stageNames = [stageCount]string{
	stageStartup:      "Startup",
	stageFramePrepare: "Frame.Prepare",
	stageTickPrepare:  "Tick.Prepare",
	stageTickUpdate:   "Tick.Update",
	stageTickResolve:  "Tick.Resolve",
	stageTickComplete: "Tick.Complete",
	stageFramePresent: "Frame.Present",
	stageShutdown:     "Shutdown",
}

// Group names an enable switch shared across stages. Systems with an empty
// group are not controlled by a switch.
type Group string

type entry struct {
	sys           core.System
	name          string
	before, after []int
	group         Group
	initialized   bool
}

// Ref identifies a system registered with [Stage.System]. Use its methods to
// configure the system's ordering, group, and diagnostic name. Changes take
// effect after the next [Schedule.Compose].
type Ref struct {
	stage *Stage
	index int
}

func (r Ref) valid() bool {
	return r.stage != nil && r.index >= 0 && r.index < len(r.stage.entries)
}

func (r Ref) entry() *entry {
	if !r.valid() {
		panic(errs.Newf("schedule", "Ref", "zero or stale Ref"))
	}
	return &r.stage.entries[r.index]
}

func (r Ref) resolve(other Ref, method string) int {
	if !r.valid() {
		panic(errs.Newf("schedule", "Ref."+method, "constraint on a zero or stale Ref"))
	}
	if !other.valid() || other.stage != r.stage {
		panic(errs.Newf("schedule", "Ref."+method, "Ref belongs to a different stage"))
	}
	return other.index
}

// Stage collects systems whose ordering constraints are resolved together.
// Obtain a stage from a [Schedule] created by [New].
type Stage struct {
	owner   *Schedule
	id      stageID
	entries []entry
}

// Run executes enabled systems sequentially in the order set by the most
// recent [Schedule.Compose]. It panics if the schedule has not been composed.
// Each registration's Init runs once, immediately before its first enabled
// Run. Each system's group is checked immediately before it runs.
//
// Commands from each system are flushed after each flight (a group of systems
// ready together), so later flights see their changes. Panics from Init, Run,
// or command application propagate and discard unflushed commands.
func (s *Stage) Run(ctx *core.Context) {
	if s.owner == nil || s.owner.plan == nil {
		panic(errs.Newf("schedule", "Stage.Run", "cannot run %s before composition", stageNames[s.id]))
	}
	type commandBatch struct {
		label    string
		commands core.Commands
	}
	var batches []commandBatch
	defer func() {
		clear(batches)
		if ctx != nil {
			ctx.Commands = core.Commands{}
		}
	}()

	for _, flight := range s.owner.plan.stages[s.id] {
		batches = batches[:0]
		for _, step := range flight {
			if step.gate != nil && !step.gate.enabled {
				continue
			}
			if ctx != nil {
				ctx.Commands = core.Commands{}
			}
			if e := step.entry; e != nil && !e.initialized {
				e.sys.Init(ctx.World)
				e.initialized = true
			}
			step.sys.Run(ctx)
			if ctx != nil {
				commands := ctx.Commands
				ctx.Commands = core.Commands{}
				if commands.HasPending() {
					batches = append(batches, commandBatch{label: step.label, commands: commands})
				}
			}
		}
		for i := range batches {
			batches[i].commands.Flush(ctx.World)
		}
		clear(batches)
	}
}

// Add registers anonymous systems in argument order. Use [Stage.System] when
// a system needs ordering constraints, a group, or a name. [Schedule.Compose]
// reports an error if any system is nil.
func (s *Stage) Add(systems ...core.System) {
	for _, sys := range systems {
		s.entries = append(s.entries, entry{sys: sys})
	}
}

// System registers sys and returns a Ref for configuring it. It panics if sys
// is nil.
func (s *Stage) System(sys core.System) Ref {
	if sys == nil {
		panic(errs.Newf("schedule", "Stage.System", "system must not be nil"))
	}
	s.entries = append(s.entries, entry{sys: sys})
	return Ref{stage: s, index: len(s.entries) - 1}
}

// Before adds a requirement that this system precede each referenced system.
// Each reference must be valid and belong to the same stage, or Before panics.
func (r Ref) Before(others ...Ref) Ref {
	e := r.entry()
	for _, other := range others {
		e.before = append(e.before, r.resolve(other, "Before"))
	}
	return r
}

// After adds a requirement that this system follow each referenced system.
// Each reference must be valid and belong to the same stage, or After panics.
func (r Ref) After(others ...Ref) Ref {
	e := r.entry()
	for _, other := range others {
		e.after = append(e.after, r.resolve(other, "After"))
	}
	return r
}

// Named sets a diagnostic label used by [Plan.Explain] and cycle reports.
// Names need not be unique. An empty name restores the default label,
// anonymous[<index>], where index is the zero-based registration order.
func (r Ref) Named(name string) Ref {
	r.entry().name = name
	return r
}

// InGroup replaces the system's group. An empty g removes the assignment.
// Use [Schedule.SetGroupEnabled] to enable or disable a group.
func (r Ref) InGroup(g Group) Ref {
	r.entry().group = g
	return r
}
