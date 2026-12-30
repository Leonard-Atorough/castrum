package castrum

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/schedule"
	"github.com/Leonard-Atorough/castrum/signal"
)

func TestAdvanceKeepsWorldChangeTickInStepWithSimTick(t *testing.T) {
	// FixedTPS 4 => fixedDT = 250ms; one 1s advance runs four fixed ticks.
	g := newTestGame(t, WithFixedTPS(4))
	var mismatches int
	g.Schedule().Tick.Update.System("change tick check", func(ctx *core.Context) error {
		if ctx.World.Tick() != ctx.Tick {
			mismatches++
		}
		return nil
	})

	for range 4 {
		advanceTestGame(t, g, 250*time.Millisecond)
	}
	if mismatches != 0 {
		t.Fatalf("world change tick diverged from Context.Tick in %d fixed ticks", mismatches)
	}
	if got := g.world.Tick(); got != 4 {
		t.Fatalf("world change tick after 4 fixed ticks = %d, want 4", got)
	}
}

func newTestGame(t *testing.T, opts ...option) *Game {
	t.Helper()
	g := New(opts...)
	return g
}

func advanceTestGame(t *testing.T, g *Game, elapsed time.Duration) {
	t.Helper()
	if err := g.Advance(elapsed); err != nil {
		t.Fatalf("Advance(%v): %v", elapsed, err)
	}
}

func TestAdvanceAccumulatesFixedTicks(t *testing.T) {
	// FixedTPS 4 => fixedDT = 250ms.
	g := newTestGame(t, WithFixedTPS(4))
	var ticks, frames int
	var frameDT, fixedDT time.Duration
	g.Schedule().Frame.Present.System("frame counter", func(ctx *core.Context) error {
		frames++
		frameDT = ctx.DeltaTime
		return nil
	})
	g.Schedule().Tick.Update.System("fixed counter", func(ctx *core.Context) error {
		ticks++
		fixedDT = ctx.DeltaTime
		return nil
	})

	step := 100 * time.Millisecond
	advanceTestGame(t, g, step)
	if ticks != 0 || frames != 1 {
		t.Fatalf("after first advance: ticks=%d frames=%d, want 0/1", ticks, frames)
	}
	if alpha := g.Alpha(); math.Abs(alpha-0.4) > 1e-9 {
		t.Errorf("alpha after first advance = %v, want 0.4", alpha)
	}

	advanceTestGame(t, g, step)
	if ticks != 0 || frames != 2 {
		t.Fatalf("after second advance: ticks=%d frames=%d, want 0/2", ticks, frames)
	}

	advanceTestGame(t, g, step)
	if ticks != 1 || frames != 3 {
		t.Fatalf("after third advance: ticks=%d frames=%d, want 1/3", ticks, frames)
	}
	if alpha := g.Alpha(); math.Abs(alpha-0.2) > 1e-9 {
		t.Errorf("alpha after third advance = %v, want 0.2", alpha)
	}
	if frameDT != step {
		t.Errorf("frame DeltaTime = %v, want %v", frameDT, step)
	}
	if fixedDT != 250*time.Millisecond {
		t.Errorf("fixed DeltaTime = %v, want 250ms", fixedDT)
	}
}

func TestAdvanceRejectsUnrepresentableScaledTime(t *testing.T) {
	for _, scale := range []float64{1e12, math.Ldexp(1, 63)} {
		g := newTestGame(t)
		if err := g.SetTimeScale(scale); err != nil {
			t.Fatal(err)
		}
		elapsed := 100 * time.Millisecond
		if scale == math.Ldexp(1, 63) {
			elapsed = time.Nanosecond
		}
		if err := g.Advance(elapsed); err == nil {
			t.Fatal("unrepresentable contribution was accepted")
		}
		if g.acc != 0 || g.Context().Tick != 0 {
			t.Fatalf("failed advance changed accumulator/tick: %v/%d", g.acc, g.Context().Tick)
		}
		if err := g.SetTimeScale(1); err != nil {
			t.Fatal(err)
		}
		advanceTestGame(t, g, g.Options().FixedDT())
		if g.Context().Tick != 1 {
			t.Fatal("failed contribution prevented recovery")
		}
	}
}

func TestAdvanceRejectsAccumulatorOverflow(t *testing.T) {
	g := newTestGame(t)
	advanceTestGame(t, g, 10*time.Millisecond)
	before := g.acc
	if err := g.SetTimeScale(math.Nextafter(math.Ldexp(1, 63), 0)); err != nil {
		t.Fatal(err)
	}
	if err := g.Advance(time.Nanosecond); err == nil || !strings.Contains(err.Error(), "accumulator") {
		t.Fatalf("Advance() = %v, want accumulator overflow", err)
	}
	if g.acc != before {
		t.Fatalf("overflow changed accumulator to %v, want %v", g.acc, before)
	}
}

func TestMaxFrameTimeClampsElapsed(t *testing.T) {
	// FixedTPS 1 => fixedDT = 1s; MaxFrameTime 50ms clamps a 10s stall.
	g := newTestGame(t, WithFixedTPS(1), WithMaxFrameTime(50*time.Millisecond))
	var ticks int
	var frameDT time.Duration
	g.Schedule().Tick.Update.System("tick counter", func(ctx *core.Context) error { ticks++; return nil })
	g.Schedule().Frame.Prepare.System("frame clock", func(ctx *core.Context) error {
		frameDT = ctx.DeltaTime
		return nil
	})

	advanceTestGame(t, g, 10*time.Second)
	if ticks != 0 {
		t.Errorf("ticks = %d, want 0 (elapsed clamped below one tick)", ticks)
	}
	if alpha := g.Alpha(); math.Abs(alpha-0.05) > 1e-9 {
		t.Errorf("alpha = %v, want 0.05", alpha)
	}
	if frameDT != 50*time.Millisecond {
		t.Errorf("frame DeltaTime = %v, want 50ms", frameDT)
	}
}

func TestMaxTicksPerFrameDropsBacklog(t *testing.T) {
	// FixedTPS 100 => fixedDT = 10ms; 1s due, capped at 5 ticks, backlog dropped.
	g := newTestGame(t, WithFixedTPS(100), WithMaxFrameTime(time.Second))
	var ticks int
	g.Schedule().Tick.Update.System("tick counter", func(ctx *core.Context) error { ticks++; return nil })

	advanceTestGame(t, g, time.Second)
	if ticks != 5 {
		t.Errorf("ticks = %d, want 5 (capped at MaxTicksPerFrame)", ticks)
	}
	if alpha := g.Alpha(); alpha != 0 {
		t.Errorf("alpha = %v, want 0 (backlog dropped)", alpha)
	}
	advanceTestGame(t, g, 0)
	if ticks != 5 {
		t.Errorf("ticks after zero elapsed = %d, want 5", ticks)
	}
}

func TestSystemErrorPropagates(t *testing.T) {
	g := newTestGame(t)
	g.Schedule().SetFailurePolicy(schedule.PanicOnFailure)
	boom := errors.New("boom")
	g.Schedule().Tick.Update.System("boom", func(ctx *core.Context) error { return boom })

	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("Advance did not panic on system failure")
			}
			err, ok := r.(error)
			if !ok {
				t.Fatalf("panic = %v (%T), want an error payload", r, r)
			}
			if !errors.Is(err, boom) {
				t.Fatalf("panic = %v, want wrapped %v", err, boom)
			}
			if !strings.Contains(err.Error(), "Tick.Update") {
				t.Errorf("panic %q should name the stage", err)
			}
		}()
		_ = g.Advance(100 * time.Millisecond)
	}()
}

func TestAdvanceDrivesStages(t *testing.T) {
	g := newTestGame(t, WithFixedTPS(10))
	s := g.Schedule()
	var got []string
	for _, step := range []struct {
		stage *schedule.Stage
		name  string
	}{
		{s.Startup, "startup"},
		{s.Frame.Prepare, "frame prepare"},
		{s.Tick.Prepare, "tick prepare"},
		{s.Tick.Update, "update"},
		{s.Tick.Resolve, "resolve"},
		{s.Tick.Complete, "complete"},
		{s.Frame.Present, "present"},
	} {
		step.stage.Add(func(*core.Context) error {
			got = append(got, step.name)
			return nil
		})
	}
	check := func(dt time.Duration, want ...string) {
		t.Helper()
		got = nil
		advanceTestGame(t, g, dt)
		if !slices.Equal(got, want) {
			t.Fatalf("Advance(%v) ran %v, want %v", dt, got, want)
		}
	}
	check(0, "frame prepare", "present")
	check(200*time.Millisecond, "frame prepare",
		"tick prepare", "update", "resolve", "complete",
		"tick prepare", "update", "resolve", "complete", "present")
	g.Pause()
	check(200*time.Millisecond, "frame prepare", "present")
}

func TestInvalidScheduleStopsStartupAndAdvanceBeforeSystems(t *testing.T) {
	for _, name := range []string{"Startup", "Advance"} {
		t.Run(name, func(t *testing.T) {
			g := newTestGame(t)
			ran := false
			record := func(*core.Context) error { ran = true; return nil }
			g.Schedule().Startup.Add(record)
			g.Schedule().Frame.Prepare.Add(record)
			g.Schedule().Frame.Present.System("invalid", record).After("missing")
			var err error
			if name == "Startup" {
				err = g.Startup()
			} else {
				err = g.Advance(0)
			}
			var unknown schedule.UnknownSystemError
			if !errors.As(err, &unknown) || unknown.Key != "missing" || ran {
				t.Fatalf("err = %v, ran = %t; want composition error before execution", err, ran)
			}
		})
	}
}

func TestStartupRunsOnce(t *testing.T) {
	g := newTestGame(t)
	var runs int
	g.Schedule().Startup.System("startup counter", func(ctx *core.Context) error { runs++; return nil })

	if err := g.Startup(); err != nil {
		t.Fatalf("first Startup: %v", err)
	}
	if runs != 1 {
		t.Fatalf("startup systems ran %d times, want 1", runs)
	}
	if err := g.Startup(); err == nil {
		t.Error("second Startup should return an error")
	}
	if runs != 1 {
		t.Errorf("second Startup ran systems again: %d runs, want 1", runs)
	}
}

type startupProbe struct{}

func TestStartupResolvesEagerBeforeSystems(t *testing.T) {
	g := newTestGame(t)
	resolved := false
	g.World().ProvideEager(func(w *core.World) (*startupProbe, error) {
		resolved = true
		return &startupProbe{}, nil
	})
	g.Schedule().Startup.System("probe", func(ctx *core.Context) error {
		if !resolved {
			t.Error("eager resource not resolved before startup systems ran")
		}
		if _, ok := ctx.World.Resource[*startupProbe](); !ok {
			t.Error("startup system fetching eager resource reported false")
		}
		return nil
	})

	if err := g.Startup(); err != nil {
		t.Fatalf("Startup: %v", err)
	}
}

func TestEngineRegistersPrevTransformCapture(t *testing.T) {
	g := newTestGame(t)
	entity := g.World().NewEntity(core.Transform{Position: geom.Vector2{X: 7, Y: 7}, Scale: geom.Vector2{X: 1, Y: 1}})
	prev, ok := entity.Component[core.PrevTransform](g.World())
	prevPos, _, _ := geom.Transformation2D(prev).FromMatrix()
	if !ok || prevPos != (geom.Vector2{X: 7, Y: 7}) {
		t.Fatalf("spawn prev = %v, ok %v, want the spawn position (7, 7)", prevPos, ok)
	}

	g.Schedule().Tick.Prepare.System("move", func(ctx *core.Context) error {
		entity.Update(ctx.World, func(transform *core.Transform) {
			transform.Position = geom.Vector2{X: 9, Y: 9}
		})
		return nil
	})
	if err := g.Advance(time.Second / 60); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	prev, ok = entity.Component[core.PrevTransform](g.World())
	prevPos, _, _ = geom.Transformation2D(prev).FromMatrix()
	if !ok || prevPos != (geom.Vector2{X: 7, Y: 7}) {
		t.Fatalf("after tick prev = %v, ok %v, want tick-start position (7, 7)", prevPos, ok)
	}
	transform, ok := entity.Component[core.Transform](g.World())
	if !ok || transform.Position != (geom.Vector2{X: 9, Y: 9}) {
		t.Fatalf("after tick transform = %v, ok %v, want moved position (9, 9)", transform, ok)
	}
	advanceTestGame(t, g, time.Second/60)
	prev, ok = entity.Component[core.PrevTransform](g.World())
	prevPos, _, _ = geom.Transformation2D(prev).FromMatrix()
	if !ok || prevPos != (geom.Vector2{X: 9, Y: 9}) {
		t.Fatalf("after second tick prev = %v, ok %v, want prior movement (9, 9)", prevPos, ok)
	}
}

func TestSignalWindowsBracketPrepareCatchUpAndPresentation(t *testing.T) {
	g := newTestGame(t, WithFixedTPS(10))
	hub := core.Must(g.World().Resource[*signal.Hub]())
	type event string
	prepare := hub.NewReader[event]()
	tick := hub.NewReader[event]()
	complete := hub.NewReader[event]()
	var seen []event
	g.Schedule().Frame.Prepare.Add(func(*core.Context) error {
		if value, ok := prepare.Next(); ok {
			t.Fatalf("previous frame leaked %q into Prepare", value)
		}
		hub.Emit(event("prepared"))
		return nil
	})
	g.Schedule().Tick.Prepare.Add(func(*core.Context) error {
		if value, ok := tick.Next(); ok {
			t.Fatalf("tick opened with stale event %q", value)
		}
		return nil
	})
	g.Schedule().Tick.Complete.Add(func(*core.Context) error {
		hub.Emit(event("completed"))
		if value, ok := complete.Next(); !ok || value != "completed" {
			t.Fatalf("complete event = %q, %t", value, ok)
		}
		return nil
	})
	g.Schedule().Frame.Present.Add(hub.Consumer(func(_ *core.Context, value event) error {
		seen = append(seen, value)
		return nil
	}))
	advanceTestGame(t, g, 200*time.Millisecond)
	advanceTestGame(t, g, 0)
	if want := []event{"prepared", "completed", "completed", "prepared"}; !slices.Equal(seen, want) {
		t.Fatalf("presentation received %v, want %v", seen, want)
	}
}

func TestFailurePolicyDefaultsToBuildFlavor(t *testing.T) {
	g := newTestGame(t)
	boom := errors.New("boom")
	g.Schedule().Tick.Update.System("boom", func(ctx *core.Context) error { return boom })

	if debugBuild {
		defer func() {
			if recover() == nil {
				t.Fatal("development build did not panic on system failure")
			}
		}()
		_ = g.Advance(100 * time.Millisecond)
		return
	}
	// Release build: logged and skipped, Advance returns normally.
	if err := g.Advance(100 * time.Millisecond); err != nil {
		t.Fatalf("release build Advance error = %v, want nil", err)
	}
}

func TestWithFailurePolicyOverridesDefault(t *testing.T) {
	g := newTestGame(t, WithFailurePolicy(schedule.ContinueOnFailure))
	boom := errors.New("boom")
	g.Schedule().Tick.Update.System("boom", func(ctx *core.Context) error { return boom })
	if err := g.Advance(100 * time.Millisecond); err != nil {
		t.Fatalf("Advance error = %v, want nil under ContinueOnFailure", err)
	}
}
