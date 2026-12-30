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

// Key names a system for ordering constraints within its stage.
type Key string

// Group names an enable switch shared across stages. The empty group has no switch.
type Group string

type entry struct {
	key    Key
	run    core.SystemFunc
	before []Key
	after  []Key
	group  Group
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
// Each system's group is checked immediately before it runs.
//
// Commands from successful systems are flushed after each flight (a group of
// systems ready together), so later flights see their changes. On a system
// error, the schedule's [FailurePolicy] decides whether to panic with a
// [SystemFailure] or continue. A panic discards unflushed commands; continuing
// discards only the failed system's commands. Command panics propagate.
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
			if err := step.run(ctx); err != nil {
				f := SystemFailure{
					Stage:  stageNames[s.id],
					System: step.label,
					Class:  errs.Classify(err),
					Err:    errs.Wrapf("schedule", "Stage.Run", err, "%s system %q", stageNames[s.id], step.label),
				}
				if !s.owner.handle(f) {
					panic(f)
				}
				continue
			}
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
// a system needs a key, ordering constraints, or a group.
func (s *Stage) Add(systems ...core.SystemFunc) {
	for _, sys := range systems {
		s.entries = append(s.entries, entry{run: sys})
	}
}

// System registers run under key and returns a handle for configuring it.
// It panics if key is empty. Duplicate keys are detected by [Schedule.Compose].
func (s *Stage) System(key Key, run core.SystemFunc) Registration {
	if key == "" {
		panic(errs.Newf("schedule", "Stage.System", "key cannot be empty"))
	}
	s.entries = append(s.entries, entry{key: key, run: run})
	return Registration{stage: s, index: len(s.entries) - 1}
}

// Registration configures one named system. Its methods return the same handle
// for chaining. Constraints may refer to systems registered later in the stage.
type Registration struct {
	stage *Stage
	index int
}

// Before adds a requirement that this system precede each named system.
func (r Registration) Before(keys ...Key) Registration {
	e := &r.stage.entries[r.index]
	e.before = append(e.before, keys...)
	return r
}

// After adds a requirement that this system follow each named system.
func (r Registration) After(keys ...Key) Registration {
	e := &r.stage.entries[r.index]
	e.after = append(e.after, keys...)
	return r
}

// InGroup replaces the system's group. An empty g removes the assignment.
func (r Registration) InGroup(g Group) Registration {
	r.stage.entries[r.index].group = g
	return r
}
