package schedule

import (
	"errors"
	"slices"
	"strings"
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

func TestStageFlushesCommandsBetweenFlights(t *testing.T) {
	w := core.NewWorld()
	entity := w.NewEntity()

	s := New()
	stage := s.Tick.Update
	var peerSawEntity, dependentSawDestroyedEntity bool
	stage.System("destroy", func(ctx *core.Context) error {
		ctx.Commands.Destroy(entity)
		return nil
	})
	stage.System("peer", func(ctx *core.Context) error {
		peerSawEntity = ctx.World.HasEntity(entity)
		return nil
	})
	stage.System("dependent", func(ctx *core.Context) error {
		dependentSawDestroyedEntity = !ctx.World.HasEntity(entity)
		return nil
	}).After("destroy")
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	stage.Run(&core.Context{World: w})
	if !peerSawEntity {
		t.Fatal("same-flight system saw a queued destroy")
	}
	if !dependentSawDestroyedEntity {
		t.Fatal("later-flight system did not see the destroyed entity")
	}
}

func TestStageDiscardsFlightCommandsOnSystemError(t *testing.T) {
	w := core.NewWorld()
	entity := w.NewEntity()

	s := New()
	stage := s.Tick.Update
	cause := errors.New("system failed")
	stage.System("queue-destroy", func(ctx *core.Context) error {
		ctx.Commands.Destroy(entity)
		return nil
	})
	stage.System("fail", func(*core.Context) error {
		return cause
	})
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	ctx := &core.Context{World: w}
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("Run did not panic on system failure")
			}
			err, ok := r.(error)
			if !ok {
				t.Fatalf("panic = %v (%T), want an error payload", r, r)
			}
			if !errors.Is(err, cause) || !strings.Contains(err.Error(), `Tick.Update system "fail"`) {
				t.Fatalf("panic = %v, want the labeled system failure", err)
			}
		}()
		stage.Run(ctx)
	}()
	if !w.HasEntity(entity) {
		t.Fatal("flight command was applied even though a system in the flight failed")
	}
	if ctx.Commands.HasPending() {
		t.Fatal("commands remained in the context after the failed flight")
	}
}

func TestStageSkipsFailedCommandAndContinues(t *testing.T) {
	w := core.NewWorld()
	s := New()
	stage := s.Tick.Update
	var peerRan, dependentRan bool
	stage.System("invalid-command", func(ctx *core.Context) error {
		ctx.Commands.Destroy(core.NewEntity(999)) // fails: not live; logged and skipped
		return nil
	})
	stage.System("peer", func(*core.Context) error {
		peerRan = true
		return nil
	})
	stage.System("dependent", func(*core.Context) error {
		dependentRan = true
		return nil
	}).After("invalid-command")
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	stage.Run(&core.Context{World: w})
	if !peerRan {
		t.Fatal("same-flight peer did not run")
	}
	if !dependentRan {
		t.Fatal("later flight did not run after a command failure")
	}
}

func TestSpawnTicketResolvesBeforeDependentFlight(t *testing.T) {
	s := New()
	stage := s.Tick.Update
	var ticket core.SpawnTicket
	var spawned core.Entity
	stage.System("spawn", func(ctx *core.Context) error {
		ticket = ctx.Commands.Spawn(core.Transform{})
		return nil
	})
	stage.System("use-spawn", func(ctx *core.Context) error {
		var ok bool
		spawned, ok = ticket.Entity()
		if !ok {
			t.Error("spawn ticket was unresolved in dependent flight")
		}
		return nil
	}).After("spawn")
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	w := core.NewWorld()
	stage.Run(&core.Context{World: w})
	if !w.HasEntity(spawned) || !spawned.HasComponent[core.Transform](w) {
		t.Fatalf("spawned entity %v is not live with its Transform", spawned)
	}
}
