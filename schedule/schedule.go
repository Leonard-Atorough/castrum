// Package schedule orders systems within the stages of a game loop.
// Register systems on the stages of a [Schedule], then call [Schedule.Compose]
// to check their dependencies and build a [Plan]. The caller determines when
// each stage runs; composing a schedule does not call any systems.
package schedule

import (
	"fmt"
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
// Compose rejects nil systems added with [Stage.Add] and dependency cycles.
// An error leaves any previous plan in place.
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
		waiting := make([]int, len(entries))
		dependents := make([][]int, len(entries))
		for i, e := range entries {
			if e.sys == nil {
				return nil, errs.Newf("schedule", "Schedule.Compose", "stage %s entry %d (%s): system must not be nil", stageNames[st.id], i, e.label(i))
			}
		}

		for i, e := range entries {
			for _, after := range e.after {
				waiting[i]++
				dependents[after] = append(dependents[after], i)
			}
			for _, before := range e.before {
				dependents[i] = append(dependents[i], before)
				waiting[before]++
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
				e := &entries[i]
				step := step{sys: e.sys, label: e.label(i), entry: e}
				if e.group != "" {
					gate := plan.groups[e.group]
					if gate == nil {
						gate = &groupState{enabled: true}
						plan.groups[e.group] = gate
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

// label names the entry for [Plan.Explain] and cycle reports: its name if
// set, otherwise its zero-based declaration index.
func (e *entry) label(index int) string {
	if e.name != "" {
		return e.name
	}
	return fmt.Sprintf("anonymous[%d]", index)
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
			names = append(names, entries[j].label(j))
		}
		names = append(names, entries[i].label(i))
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

// DependencyCycleError reports one dependency cycle. Path lists the system
// labels in ordering direction, repeating the first label at the end to close
// the loop.
type DependencyCycleError struct {
	Path string
}

// Error describes the cycle using its path.
func (e DependencyCycleError) Error() string {
	return errs.Newf("schedule", "DependencyCycle", "dependency cycle: %s", e.Path).Error()
}
