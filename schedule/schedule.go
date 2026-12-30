// Package schedule orders systems within the stages of a game loop.
// Register systems on the stages of a [Schedule], then call [Schedule.Compose]
// to check their dependencies and build a [Plan]. The caller determines when
// each stage runs; composing a schedule does not call any systems.
package schedule

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/Leonard-Atorough/castrum/errs"
)

// Schedule holds the Startup stage and the stages of a fixed tick and a frame.
// Use [New] to obtain a schedule with all stage handles initialized.
type Schedule struct {
	Startup  *Stage
	Tick     TickStages
	Frame    FrameStages
	Shutdown *Stage

	stages [stageCount]*Stage
	plan   *Plan
	policy FailurePolicy
}

// TickStages separates fixed-tick work into preparation (Prepare), simulation
// changes (Update), resolution of those changes (Resolve), and Complete.
type TickStages struct {
	Prepare  *Stage
	Update   *Stage
	Resolve  *Stage
	Complete *Stage
}

// FrameStages separates frame preparation (Prepare) from presentation (Present).
type FrameStages struct {
	Prepare *Stage
	Present *Stage
}

// New returns an empty schedule ready for registration.
func New() *Schedule {
	s := &Schedule{}
	for id := range stageCount {
		s.stages[id] = &Stage{owner: s, id: id}
	}
	s.Startup = s.stages[stageStartup]
	s.Tick = TickStages{
		Prepare:  s.stages[stageTickPrepare],
		Update:   s.stages[stageTickUpdate],
		Resolve:  s.stages[stageTickResolve],
		Complete: s.stages[stageTickComplete],
	}
	s.Frame = FrameStages{
		Prepare: s.stages[stageFramePrepare],
		Present: s.stages[stageFramePresent],
	}
	s.Shutdown = s.stages[stageShutdown]
	return s
}

// Compose checks the registrations and replaces the current plan on success.
// Within each stage, systems with no prerequisites form the first flight in
// declaration order. Systems made ready by one flight join the next in the
// order they became ready. Sharing a flight does not imply concurrency safety.
//
// Compose rejects nil functions, duplicate or unknown keys within a stage,
// and dependency cycles. An error leaves any previous plan in place.
// Each successful composition starts all named groups enabled.
func (s *Schedule) Compose() (*Plan, error) {
	plan := &Plan{
		groups: make(map[Group]*groupState),
	}
	for _, st := range s.stages {
		if st == nil {
			continue
		}
		if len(st.entries) == 0 {
			continue
		}

		entries := st.entries
		indexByKey := make(map[Key]int)
		waiting := make([]int, len(entries))
		dependents := make([][]int, len(entries))
		for i, e := range entries {
			if e.run == nil {
				return nil, errs.Newf("schedule", "Schedule.Compose", "stage %d entry %d (%q): system must not be nil", st.id, i, e.key)
			}
			if e.key == "" {
				continue // anonymous systems have no name to lookup
			}

			if _, exists := indexByKey[e.key]; exists {
				return nil, DuplicateKeyError{Key: e.key}
			}
			indexByKey[e.key] = i
		}

		for i, e := range entries {

			for _, after := range e.after {
				j, ok := indexByKey[after]
				if !ok {
					return nil, UnknownSystemError{Key: after, Direction: "after"}
				}
				waiting[i]++
				dependents[j] = append(dependents[j], i)
			}
			for _, before := range e.before {
				j, ok := indexByKey[before]
				if !ok {
					return nil, UnknownSystemError{Key: before, Direction: "before"}
				}
				dependents[i] = append(dependents[i], j)
				waiting[j]++
			}
		}

		ready := make([]int, 0, len(entries))
		for i, count := range waiting {
			if count == 0 {
				ready = append(ready, i)
			}
		}

		for start := 0; start < len(ready); {
			current := ready[start:]
			start = len(ready) // Newly ready entries belong to the next flight.
			steps := make(flight, 0, len(current))
			for _, i := range current {
				entry := entries[i]
				step := step{run: entry.run, label: string(entry.key)}
				if entry.key == "" {
					step.label = fmt.Sprintf("anonymous[%d]", i)
				}
				if entry.group != "" {
					gate := plan.groups[entry.group]
					if gate == nil {
						gate = &groupState{enabled: true}
						plan.groups[entry.group] = gate
					}
					step.gate = gate
				}
				steps = append(steps, step)

				for _, dependent := range dependents[i] {
					waiting[dependent]--
					if waiting[dependent] == 0 {
						ready = append(ready, dependent)
					}
				}
			}
			plan.stages[st.id] = append(plan.stages[st.id], steps)
		}
		if len(ready) != len(entries) {
			return nil, DependencyCycleError{Path: reportCycle(entries, waiting, dependents)}
		}
	}

	s.plan = plan
	return plan, nil
}

// Plan returns the last successfully composed plan, or nil before composition.
func (s *Schedule) Plan() *Plan { return s.plan }

// SetGroupEnabled sets the enabled state of g across the current plan's stages.
// It has no effect before composition or if the plan has no such group.
func (s *Schedule) SetGroupEnabled(g Group, enabled bool) {
	if s.plan == nil {
		return
	}
	if gate, ok := s.plan.groups[g]; ok {
		gate.enabled = enabled
	}
}

func reportCycle(entries []entry, waiting []int, dependents [][]int) string {
	state := make([]visitState, len(entries))
	for i := range waiting {
		if waiting[i] <= 0 {
			continue
		}
		if report := visit(i, waiting, entries, dependents, nil, state); report != "" {
			return report
		}
	}
	return ""
}

type visitState uint8

const (
	unvisited visitState = iota
	onPath
	finished
)

func visit(i int, waiting []int, entries []entry, dependents [][]int, path []int, state []visitState) string {
	switch state[i] {
	case finished:
		return ""
	case onPath:
		path = path[slices.Index(path, i):]
		var names []string
		for _, j := range path {
			names = append(names, string(entries[j].key))
		}
		names = append(names, string(entries[i].key))
		return strings.Join(names, " -> ")
	}
	state[i] = onPath
	path = append(path, i)
	for _, d := range dependents[i] {
		if waiting[d] > 0 {
			if report := visit(d, waiting, entries, dependents, path, state); report != "" {
				return report
			}
		}
	}
	state[i] = finished
	return ""
}

// DuplicateKeyError identifies a Key registered more than once in one stage.
type DuplicateKeyError struct {
	Key Key
}

// Error names the duplicate key.
func (e DuplicateKeyError) Error() string {
	return errs.Newf("schedule", "DuplicateKey", "duplicate key: %s", e.Key).Error()
}

// UnknownSystemError identifies a Key referenced but not registered in the same
// stage. Direction is the constraint that referenced it: "before" or "after".
type UnknownSystemError struct {
	Key       Key
	Direction string
}

// Error names the missing key and its constraint.
func (e UnknownSystemError) Error() string {
	return errs.Newf("schedule", "UnknownSystem", "unknown system %s in %s", e.Key, e.Direction).Error()
}

// DependencyCycleError reports one dependency cycle. Path lists the keys in
// ordering direction, repeating the first key at the end to close the loop.
type DependencyCycleError struct {
	Path string
}

// Error describes the cycle using its path.
func (e DependencyCycleError) Error() string {
	return errs.Newf("schedule", "DependencyCycle", "dependency cycle: %s", e.Path).Error()
}

// SystemFailure describes a system error passed to a [FailurePolicy] or used
// as the panic value when a stage halts.
type SystemFailure struct {
	Stage  string     // e.g. "Tick.Update"
	System string     // key or "anonymous[N]"
	Class  errs.Class // classified from Err via [errs.Classify]
	Err    error      // wrapped with the stage and system label
}

var _ error = *new(SystemFailure)

// Error describes the failed system and its error.
func (f SystemFailure) Error() string {
	return fmt.Sprintf("%s system %q: %v", f.Stage, f.System, f.Err)
}

// Unwrap returns the wrapped system error.
func (f SystemFailure) Unwrap() error { return f.Err }

// FailurePolicy decides how a stage handles a system error. Returning false
// panics with the failure; returning true discards the failed system's queued
// commands and continues. Other effects of the system are not rolled back.
// The policy does not handle panics.
type FailurePolicy func(SystemFailure) bool

// SetFailurePolicy installs the policy stages consult on system failure. A nil
// policy restores the default: halt by panicking.
func (s *Schedule) SetFailurePolicy(p FailurePolicy) { s.policy = p }

func (s *Schedule) handle(f SystemFailure) (cont bool) {
	if s.policy == nil {
		return false
	}
	return s.policy(f)
}

// PanicOnFailure halts the stage by panicking with the [SystemFailure].
// This is the default when no policy is set.
func PanicOnFailure(f SystemFailure) bool {
	return false
}

// ContinueOnFailure continues after a system failure without logging it.
// See [FailurePolicy] for the effects of continuing.
func ContinueOnFailure(f SystemFailure) bool {
	return true
}

// LogOnFailure logs the failure with [slog.Warn] and continues.
// See [FailurePolicy] for the effects of continuing.
func LogOnFailure(f SystemFailure) bool {
	slog.Warn("schedule: system failed; skipping", "stage", f.Stage, "system", f.System, "class", f.Class.String(), "error", f.Err)
	return true
}

// Spec returns [PanicOnFailure] if dev is true and [LogOnFailure] otherwise.
func Spec(dev bool) FailurePolicy {
	if dev {
		return PanicOnFailure
	}
	return LogOnFailure
}
