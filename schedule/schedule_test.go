package schedule

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestComposeRejectsNilSystem(t *testing.T) {
	s := New()
	s.Frame.Present.Add(nil)
	plan, err := s.Compose()
	if err == nil || !strings.Contains(err.Error(), "system must not be nil") ||
		plan != nil || s.plan != nil {
		t.Errorf("expected nil-system error and no plan, got plan %p, stored %p, error %v", plan, s.plan, err)
	}
}

func TestSystemRejectsNilSystem(t *testing.T) {
	s := New()
	stage := s.Frame.Present
	defer func() {
		if recover() == nil {
			t.Error("System accepted a nil system")
		}
		if got := len(stage.entries); got != 0 {
			t.Errorf("got %d entries, want none after the rejected system", got)
		}
	}()
	stage.System(nil)
}

func TestComposeReportsClosedCycle(t *testing.T) {
	run := core.SystemFunc(func(*core.Context) {})
	for _, tc := range []struct {
		name     string
		register func(*Stage)
		paths    []string
	}{
		{
			name: "dead end before return edge",
			register: func(s *Stage) {
				camera := s.System(run).Named("camera")
				hud := s.System(run).Named("hud")
				overlay := s.System(run).Named("overlay")
				camera.Before(hud)
				hud.Before(overlay, camera)
			},
			paths: []string{"camera -> hud -> camera", "hud -> camera -> hud"},
		},
		{
			name: "rejoining a finished branch is not a cycle",
			register: func(s *Stage) {
				root := s.System(run).Named("root")
				left := s.System(run).Named("left")
				right := s.System(run).Named("right")
				leaf := s.System(run).Named("leaf")
				root.Before(left, right, root)
				left.Before(leaf)
				right.Before(leaf)
			},
			paths: []string{"root -> root"},
		},
		{
			name: "self cycle reached through a blocked prefix",
			register: func(s *Stage) {
				bridge := s.System(run).Named("bridge")
				sink := s.System(run).Named("sink")
				source := s.System(run).Named("source")
				bridge.After(source).Before(sink)
				sink.After(sink)
				source.After(source)
			},
			paths: []string{"sink -> sink", "source -> source"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New()
			s.Frame.Present.Add(run)
			tc.register(s.Frame.Present)
			_, err := s.Compose()
			var cycle DependencyCycleError
			if !errors.As(err, &cycle) {
				t.Fatalf("Compose() error = %v, want DependencyCycleError", err)
			}

			if !slices.Contains(tc.paths, cycle.Path) {
				t.Errorf("cycle path = %q, want one of %v", cycle.Path, tc.paths)
			}
		})
	}
}

func TestExplainShowsComposedFlights(t *testing.T) {
	s := New()
	stage := s.Frame.Present
	run := core.SystemFunc(func(*core.Context) {})
	present := stage.System(run).Named("present")
	mix := stage.System(run).Named("mix")
	hud := stage.System(run).Named("hud")
	camera := stage.System(run).Named("camera")
	audio := stage.System(run).Named("audio")
	present.After(hud, mix)
	mix.After(audio)
	hud.After(camera)
	audio.InGroup("sound")
	s.Startup.Add(run)

	plan, err := s.Compose()
	if err != nil {
		t.Fatal(err)
	}
	s.SetGroupEnabled("sound", false)
	want := `Startup:
  flight 1: "anonymous[0]"
Frame.Prepare:
Tick.Prepare:
Tick.Update:
Tick.Resolve:
Tick.Complete:
Frame.Present:
  flight 1: "camera" "audio"
  flight 2: "hud" "mix"
  flight 3: "present"
Shutdown:`
	if got := plan.Explain(); got != want {
		t.Errorf("Explain():\n%s\nwant:\n%s", got, want)
	}
}

func TestRunUsesCompiledOrderAndLiveGroups(t *testing.T) {
	s := New()
	stage := s.Tick.Update
	ctx := &core.Context{}
	var calls []string
	record := func(label string) core.SystemFunc {
		return func(got *core.Context) {
			if got != ctx {
				t.Fatal("system received a different context")
			}
			calls = append(calls, label)
		}
	}
	first := stage.System(core.SystemFunc(func(ctx *core.Context) {
		s.SetGroupEnabled("debug", false)
		record("first")(ctx)
	}))
	last := stage.System(record("last")).After(first)
	stage.System(record("debug")).InGroup("debug")
	stage.System(record("other"))
	_ = last
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("Run succeeded before composition")
			}
			if err, ok := r.(error); !ok || !strings.Contains(err.Error(), "before composition") {
				t.Fatalf("panic = %v, want an error naming composition", r)
			}
		}()
		stage.Run(ctx)
	}()
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	stage.Run(ctx)
	if !slices.Equal(calls, []string{"first", "other", "last"}) {
		t.Errorf("unexpected call order: %v", calls)
	}
}

func TestRunPropagatesSystemPanic(t *testing.T) {
	s := New()
	cause := errors.New("failed")
	s.Startup.Add(core.SystemFunc(func(*core.Context) { panic(cause) }), core.SystemFunc(func(*core.Context) {
		t.Fatal("ran after panic")
	}))
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("Run did not propagate the system panic")
		}
		if err, ok := r.(error); !ok || !errors.Is(err, cause) {
			t.Fatalf("panic = %v, want the system's error value", r)
		}
	}()
	s.Startup.Run(&core.Context{})
}

func TestInitRunsOnceBeforeFirstEnabledRun(t *testing.T) {
	s := New()
	var inits, runs int
	stateful := &countingSystem{inits: &inits, runs: &runs}
	s.Tick.Update.System(stateful)
	s.Tick.Update.System(core.SystemFunc(func(*core.Context) {})).InGroup("off")
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	ctx := &core.Context{}
	s.Tick.Update.Run(ctx)
	s.Tick.Update.Run(ctx)
	if inits != 1 || runs != 2 {
		t.Errorf("inits = %d, runs = %d; want 1 init and 2 runs", inits, runs)
	}
}

type countingSystem struct {
	inits, runs *int
}

func (c *countingSystem) Init(w *core.World)    { *c.inits++ }
func (c *countingSystem) Run(ctx *core.Context) { *c.runs++ }
