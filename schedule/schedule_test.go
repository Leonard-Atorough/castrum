package schedule

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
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

func TestRunPanicsWithSystemFailureByDefault(t *testing.T) {
	s := New()
	cause := errors.New("failed")
	s.Startup.Add(func(*core.Context) error { return cause }, func(*core.Context) error {
		t.Fatal("ran after failure")
		return nil
	})
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("Run did not panic on system failure")
		}
		err, ok := r.(error)
		if !ok {
			t.Fatalf("panic = %v (%T), want an error payload", r, r)
		}
		if !errors.Is(err, cause) || !strings.Contains(err.Error(), `Startup system "anonymous[0]"`) {
			t.Errorf("expected labeled, wrapped failure, got %v", err)
		}
	}()
	s.Startup.Run(&core.Context{})
}

func TestFailurePolicySkipsFailedSystemAndContinues(t *testing.T) {
	s := New()
	cause := errors.New("failed")
	s.SetFailurePolicy(func(f SystemFailure) bool {
		if !errors.Is(f.Err, cause) || f.Stage != "Startup" || f.System != "anonymous[0]" {
			t.Errorf("unexpected SystemFailure: %+v", f)
		}
		return true
	})
	var afterRan bool
	s.Startup.Add(func(*core.Context) error { return cause }, func(*core.Context) error {
		afterRan = true
		return nil
	})
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	s.Startup.Run(&core.Context{})
	if !afterRan {
		t.Fatal("system after the failed one did not run under a continue policy")
	}
}

func TestSpecSelectsPolicyByBuildFlavor(t *testing.T) {
	f := SystemFailure{Stage: "Startup", System: "s", Err: errors.New("boom")}
	if schedule := Spec(true); schedule(f) {
		t.Error("Spec(true) continued; development builds must panic")
	}
	if Spec(false)(f) != true {
		t.Error("Spec(false) halted; shipped builds must log and continue")
	}
}

func TestSystemFailureClassifiesError(t *testing.T) {
	cause := errors.New("bad save data")
	var got SystemFailure
	s := New()
	s.SetFailurePolicy(func(f SystemFailure) bool {
		got = f
		return true
	})
	s.Startup.Add(func(*core.Context) error { return errs.WithClass(errs.ClassData, cause) })
	if _, err := s.Compose(); err != nil {
		t.Fatal(err)
	}
	s.Startup.Run(&core.Context{})
	if got.Class != errs.ClassData || !errors.Is(got.Err, cause) {
		t.Errorf("classified failure = %+v, want errs.ClassData wrapping %v", got, cause)
	}

	got = SystemFailure{}
	s2 := New()
	s2.SetFailurePolicy(func(f SystemFailure) bool {
		got = f
		return true
	})
	s2.Startup.Add(func(*core.Context) error { return errors.New("plain") })
	if _, err := s2.Compose(); err != nil {
		t.Fatal(err)
	}
	s2.Startup.Run(&core.Context{})
	if got.Class != errs.ClassUnspecified {
		t.Errorf("unclassed failure Class = %v, want errs.ClassUnspecified", got.Class)
	}
}
