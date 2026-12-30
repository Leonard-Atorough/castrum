package schedule

import (
	"errors"
	"slices"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestRegistrationAccumulatesAndCopiesDependencies(t *testing.T) {
	stage := New().Frame.Present
	r := stage.System("hud", core.Func(func(*core.Context) {}))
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
	run := core.Func(func(*core.Context) {})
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
	stage.System("destroy", core.Func(func(ctx *core.Context) {
		ctx.Commands.Destroy(entity)
	}))
	stage.System("peer", core.Func(func(ctx *core.Context) {
		peerSawEntity = ctx.World.HasEntity(entity)
	}))
	stage.System("dependent", core.Func(func(ctx *core.Context) {
		dependentSawDestroyedEntity = !ctx.World.HasEntity(entity)
	})).After("destroy")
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
	stage.System("queue-destroy", core.Func(func(ctx *core.Context) {
		ctx.Commands.Destroy(entity)
	}))
	stage.System("fail", core.Func(func(*core.Context) {
		panic(cause)
	}))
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
			if !errors.Is(err, cause) {
				t.Fatalf("panic = %v, want the system's error value", err)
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
	stage.System("invalid-command", core.Func(func(ctx *core.Context) {
		ctx.Commands.Destroy(core.NewEntity(999)) // fails: not live; logged and skipped
	}))
	stage.System("peer", core.Func(func(*core.Context) {
		peerRan = true
	}))
	stage.System("dependent", core.Func(func(*core.Context) {
		dependentRan = true
	})).After("invalid-command")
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
	stage.System("spawn", core.Func(func(ctx *core.Context) {
		ticket = ctx.Commands.Spawn(core.Transform{})

	}))
	stage.System("use-spawn", core.Func(func(ctx *core.Context) {
		var ok bool
		spawned, ok = ticket.Entity()
		if !ok {
			t.Error("spawn ticket was unresolved in dependent flight")
		}

	})).After("spawn")
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	w := core.NewWorld()
	stage.Run(&core.Context{World: w})
	if !w.HasEntity(spawned) || !spawned.HasComponent[core.Transform](w) {
		t.Fatalf("spawned entity %v is not live with its Transform", spawned)
	}
}
