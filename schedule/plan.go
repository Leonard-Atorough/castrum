package schedule

import (
	"fmt"
	"strings"

	"github.com/Leonard-Atorough/castrum/core"
)

// Plan holds a composed order of systems and their group switches. Later
// registrations do not affect it; compose again to include them in a new plan.
type Plan struct {
	stages [stageCount][]flight
	groups map[Group]*groupState
}

// A flight contains steps ready at the same time, not necessarily safe to run concurrently.
type flight []step

type step struct {
	sys   core.System
	label string
	gate  *groupState
	entry *entry
}

type groupState struct {
	enabled bool
}

// Explain lists stages and their numbered flights in plan order, including
// systems in disabled groups. Anonymous labels use zero-based declaration indices.
func (p *Plan) Explain() string {
	var out strings.Builder
	for id, flights := range p.stages {
		if id != 0 {
			out.WriteByte('\n')
		}
		out.WriteString(stageNames[id])
		out.WriteByte(':')
		for i, flight := range flights {
			fmt.Fprintf(&out, "\n  flight %d:", i+1)
			for _, step := range flight {
				fmt.Fprintf(&out, " %q", step.label)
			}
		}
	}
	return out.String()
}
