package schedule

import (
	"errors"
	"slices"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestRefAccumulatesDependencies(t *testing.T) {
	stage := New().Frame.Present
	run := core.SystemFunc(func(*core.Context) {})
	draw := stage.System(run)
	camera := stage.System(run)
	overlay := stage.System(run)
	score := stage.System(run)
	hud := stage.System(run)
	hud.Before(draw).After(camera)
	hud.Before(overlay).After(score)

	e := stage.entries[4]
	if want := []int{0, 2}; !slices.Equal(e.before, want) {
		t.Errorf("before = %v, want %v", e.before, want)
	}
	if want := []int{1, 3}; !slices.Equal(e.after, want) {
		t.Errorf("after = %v, want %v", e.after, want)
	}
}

func TestRefRejectsForeignAndZeroRefs(t *testing.T) {
	s := New()
	run := core.SystemFunc(func(*core.Context) {})
	present := s.Frame.Present.System(run)
	tick := s.Tick.Update.System(run)
	var zero Ref
	for _, tc := range []struct {
		name string
		call func()
	}{
		{"cross-stage After", func() { present.After(tick) }},
		{"cross-stage Before", func() { present.Before(tick) }},
		{"zero Ref After", func() { present.After(zero) }},
		{"zero Ref Before", func() { present.Before(zero) }},
		{"zero Ref as receiver", func() { zero.After(present) }},
		{"zero Ref Named", func() { zero.Named("x") }},
		{"zero Ref InGroup", func() { zero.InGroup("g") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected a panic")
				}
			}()
			tc.call()
		})
	}
}

func TestStageFlushesCommandsBetweenFlights(t *testing.T) {
	w := core.NewWorld()
	entity := w.NewEntity()

	s := New()
	stage := s.Tick.Update
	var peerSawEntity, dependentSawDestroyedEntity bool
	destroy := stage.System(core.SystemFunc(func(ctx *core.Context) {
		ctx.Commands.Destroy(entity)
	}))
	stage.System(core.SystemFunc(func(ctx *core.Context) {
		peerSawEntity = ctx.World.HasEntity(entity)
	}))
	stage.System(core.SystemFunc(func(ctx *core.Context) {
		dependentSawDestroyedEntity = !ctx.World.HasEntity(entity)
	})).After(destroy)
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
	stage.System(core.SystemFunc(func(ctx *core.Context) {
		ctx.Commands.Destroy(entity)
	}))
	stage.System(core.SystemFunc(func(*core.Context) {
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
	invalid := stage.System(core.SystemFunc(func(ctx *core.Context) {
		ctx.Commands.Destroy(core.NewEntity(999)) // fails: not live; logged and skipped
	}))
	stage.System(core.SystemFunc(func(*core.Context) {
		peerRan = true
	}))
	stage.System(core.SystemFunc(func(*core.Context) {
		dependentRan = true
	})).After(invalid)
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
	spawn := stage.System(core.SystemFunc(func(ctx *core.Context) {
		ticket = ctx.Commands.Spawn(core.Transform{})

	}))
	stage.System(core.SystemFunc(func(ctx *core.Context) {
		var ok bool
		spawned, ok = ticket.Entity()
		if !ok {
			t.Error("spawn ticket was unresolved in dependent flight")
		}

	})).After(spawn)
	if _, err := s.Compose(); err != nil {
		t.Fatalf("Compose: %v", err)
	}

	w := core.NewWorld()
	stage.Run(&core.Context{World: w})
	if !w.HasEntity(spawned) || !spawned.HasComponent[core.Transform](w) {
		t.Fatalf("spawned entity %v is not live with its Transform", spawned)
	}
}
