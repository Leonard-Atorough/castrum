package schedule

import (
	"slices"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestRegistrationAccumulatesAndCopiesDependencies(t *testing.T) {
	stage := New().Frame.Present
	r := stage.System("hud", func(*core.Context) error { return nil })
	before := []Key{"draw"}
	after := []Key{"camera"}
	r.Before(before...).After(after...)
	before[0], after[0] = "changed", "changed"
	r.Before("overlay").After("score")

	e := stage.entries[0]
	if want := []Key{"draw", "overlay"}; !slices.Equal(e.before, want) {
		t.Errorf("before = %v, want %v", e.before, want)
	}
	if want := []Key{"camera", "score"}; !slices.Equal(e.after, want) {
		t.Errorf("after = %v, want %v", e.after, want)
	}
}

func TestSystemRejectsEmptyKey(t *testing.T) {
	stage := New().Tick.Update
	run := func(*core.Context) error { return nil }
	stage.Add(run)
	defer func() {
		if recover() == nil {
			t.Error("System accepted an empty key")
		}
		if got := len(stage.entries); got != 1 {
			t.Errorf("got %d entries, want only the anonymous system", got)
		}
	}()
	stage.System("", run)
}
