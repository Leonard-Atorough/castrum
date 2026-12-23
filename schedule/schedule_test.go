package schedule

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestComposeRejectsNilSystem(t *testing.T) {
	for _, key := range []Key{"", "camera"} {
		s := New()
		if key == "" {
			s.Frame.Present.Add(nil)
		} else {
			s.Frame.Present.System(key, nil)
		}
		plan, err := s.Compose()
		if err == nil || !strings.Contains(err.Error(), "system must not be nil") ||
			plan != nil || s.plan != nil {
			t.Errorf("key %q: expected nil-system error and no plan, got plan %p, stored %p, error %v", key, plan, s.plan, err)
		}
	}
}

func TestComposeReportsClosedCycle(t *testing.T) {
	run := func(*core.Context) error { return nil }
	for _, tc := range []struct {
		name     string
		register func(*Stage)
		paths    []string
	}{
		{
			name: "dead end before return edge",
			register: func(s *Stage) {
				s.System("camera", run).Before("hud")
				s.System("hud", run).Before("overlay", "camera")
				s.System("overlay", run)
			},
			paths: []string{"camera -> hud -> camera", "hud -> camera -> hud"},
		},
		{
			name: "rejoining a finished branch is not a cycle",
			register: func(s *Stage) {
				s.System("root", run).Before("left", "right", "root")
				s.System("left", run).Before("leaf")
				s.System("right", run).Before("leaf")
				s.System("leaf", run)
			},
			paths: []string{"root -> root"},
		},
		{
			name: "self cycle reached through a blocked prefix",
			register: func(s *Stage) {
				s.System("bridge", run).After("source").Before("sink")
				s.System("sink", run).After("sink")
				s.System("source", run).After("source")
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
	run := func(*core.Context) error { return nil }
	stage.System("present", run).After("hud", "mix")
	stage.System("mix", run).After("audio")
	stage.System("hud", run).After("camera")
	stage.System("camera", run)
	stage.System("audio", run).InGroup("sound")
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
		return func(got *core.Context) error {
			if got != ctx {
				t.Fatal("system received a different context")
			}
			calls = append(calls, label)
			return nil
		}
	}
	stage.System("last", record("last")).After("first")
	stage.System("first", func(ctx *core.Context) error {
		s.SetGroupEnabled("debug", false)
		return record("first")(ctx)
	})
	stage.System("debug", record("debug")).InGroup("debug")
	stage.System("other", record("other"))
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
		_ = stage.Run(ctx)
	}()
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	if err := stage.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"first", "other", "last"}) {
		t.Errorf("unexpected call order: %v", calls)
	}
}

func TestRunStopsAtAnonymousFailure(t *testing.T) {
	s := New()
	cause := errors.New("failed")
	s.Startup.Add(func(*core.Context) error { return cause }, func(*core.Context) error {
		t.Fatal("ran after failure")
		return nil
	})
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	if err := s.Startup.Run(&core.Context{}); !errors.Is(err, cause) || !strings.Contains(err.Error(), `Startup system "anonymous[0]"`) {
		t.Errorf("expected labeled, wrapped failure, got %v", err)
	}
}
