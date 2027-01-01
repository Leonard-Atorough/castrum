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

func newTestGame(t *testing.T, opts ...option) *Game {
	t.Helper()
	return New(opts...)
}

func advanceTestGame(t *testing.T, g *Game, elapsed time.Duration) {
	t.Helper()
	if err := g.Advance(elapsed); err != nil {
		t.Fatalf("Advance(%v): %v", elapsed, err)
	}
}

func checkAlpha(t *testing.T, g *Game, want float64) {
	t.Helper()
	if math.Abs(g.Alpha()-want) > 1e-9 {
		t.Errorf("Alpha = %v, want %v", g.Alpha(), want)
	}
}

func TestAdvanceKeepsWorldChangeTickInStepWithSimTick(t *testing.T) {
	// FixedTPS 4 => fixedDT = 250ms; one 1s advance runs four fixed ticks.
	g := newTestGame(t, WithFixedTPS(4))
	var mismatches int
	g.Schedule().Tick.Update.System("change tick check", core.Func(func(ctx *core.Context) {
		if ctx.World.Tick() != ctx.Tick {
			mismatches++
		}
	}))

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

func TestAdvanceAccumulatesFixedTicks(t *testing.T) {
	// FixedTPS 4 => fixedDT = 250ms.
	g := newTestGame(t, WithFixedTPS(4))
	var ticks, frames int
	var frameDT, fixedDT time.Duration
	g.Schedule().Frame.Present.System("frame counter", core.Func(func(ctx *core.Context) {
		frames++
		frameDT = ctx.DeltaTime
	}))
	g.Schedule().Tick.Update.System("fixed counter", core.Func(func(ctx *core.Context) {
		ticks++
		fixedDT = ctx.DeltaTime
	}))

	step := 100 * time.Millisecond
	advanceTestGame(t, g, step)
	if ticks != 0 || frames != 1 {
		t.Fatalf("after first advance: ticks=%d frames=%d, want 0/1", ticks, frames)
	}
	checkAlpha(t, g, 0.4)

	advanceTestGame(t, g, step)
	if ticks != 0 || frames != 2 {
		t.Fatalf("after second advance: ticks=%d frames=%d, want 0/2", ticks, frames)
	}

	advanceTestGame(t, g, step)
	if ticks != 1 || frames != 3 {
		t.Fatalf("after third advance: ticks=%d frames=%d, want 1/3", ticks, frames)
	}
	checkAlpha(t, g, 0.2)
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
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))
	g.Schedule().Frame.Prepare.System("frame clock", core.Func(func(ctx *core.Context) {
		frameDT = ctx.DeltaTime
	}))

	advanceTestGame(t, g, 10*time.Second)
	if ticks != 0 {
		t.Errorf("ticks = %d, want 0 (elapsed clamped below one tick)", ticks)
	}
	checkAlpha(t, g, 0.05)
	if frameDT != 50*time.Millisecond {
		t.Errorf("frame DeltaTime = %v, want 50ms", frameDT)
	}
}

func TestMaxTicksPerFrameDropsBacklog(t *testing.T) {
	// FixedTPS 100 => fixedDT = 10ms; 1s due, capped at 5 ticks, backlog dropped.
	g := newTestGame(t, WithFixedTPS(100), WithMaxFrameTime(time.Second))
	var ticks int
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))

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
		name := step.name
		step.stage.Add(core.Func(func(*core.Context) {
			got = append(got, name)
		}))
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
			record := core.Func(func(*core.Context) { ran = true })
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
	g.Schedule().Startup.System("startup counter", core.Func(func(*core.Context) { runs++ }))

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
	g.Schedule().Startup.System("probe", core.Func(func(ctx *core.Context) {
		if !resolved {
			t.Error("eager resource not resolved before startup systems ran")
		}
		if _, ok := ctx.World.Resource[*startupProbe](); !ok {
			t.Error("startup system fetching eager resource reported false")
		}
	}))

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

	g.Schedule().Tick.Prepare.System("move", core.Func(func(ctx *core.Context) {
		entity.Update(ctx.World, func(transform *core.Transform) {
			transform.Position = geom.Vector2{X: 9, Y: 9}
		})
	}))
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
	g.Schedule().Frame.Prepare.Add(core.Func(func(*core.Context) {
		if value, ok := prepare.Next(); ok {
			t.Fatalf("previous frame leaked %q into Prepare", value)
		}
		hub.Emit(event("prepared"))
	}))
	g.Schedule().Tick.Prepare.Add(core.Func(func(*core.Context) {
		if value, ok := tick.Next(); ok {
			t.Fatalf("tick opened with stale event %q", value)
		}
	}))
	g.Schedule().Tick.Complete.Add(core.Func(func(*core.Context) {
		hub.Emit(event("completed"))
		if value, ok := complete.Next(); !ok || value != "completed" {
			t.Fatalf("complete event = %q, %t", value, ok)
		}
	}))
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

func TestFrameSystemPauseAppliesWithinSameAdvance(t *testing.T) {
	// Advance reads the paused flag after Frame.Prepare.
	g := newTestGame(t, WithFixedTPS(4))
	var ticks, frames int
	g.Schedule().Frame.Prepare.System("pauser", core.Func(func(*core.Context) {
		frames++
		g.Pause()
	}))
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))

	advanceTestGame(t, g, 250*time.Millisecond)
	if frames != 1 || ticks != 0 {
		t.Fatalf("frame-system Pause: frames=%d ticks=%d, want 1/0 (same-call boundary)", frames, ticks)
	}
	advanceTestGame(t, g, 250*time.Millisecond)
	if frames != 2 || ticks != 0 {
		t.Fatalf("while paused: frames=%d ticks=%d, want 2/0", frames, ticks)
	}
}

func TestFrameSystemResumeAppliesWithinSameAdvance(t *testing.T) {
	g := newTestGame(t, WithFixedTPS(4))
	g.Pause()
	var ticks, frames int
	g.Schedule().Frame.Prepare.System("resumer", core.Func(func(*core.Context) {
		frames++
		g.Resume()
	}))
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))

	advanceTestGame(t, g, 250*time.Millisecond)
	if frames != 1 || ticks != 1 {
		t.Fatalf("frame-system Resume: frames=%d ticks=%d, want 1/1 (resume applies to the same call)", frames, ticks)
	}
}

func TestFrameSystemTimeScaleAppliesWithinSameAdvance(t *testing.T) {
	// FixedTPS 10 => fixedDT = 100ms; scale 2 doubles the contribution.
	g := newTestGame(t, WithFixedTPS(10))
	var ticks, frames int
	g.Schedule().Frame.Prepare.System("scaler", core.Func(func(*core.Context) {
		frames++
		if err := g.SetTimeScale(2); err != nil {
			t.Fatal(err)
		}
	}))
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))

	advanceTestGame(t, g, 100*time.Millisecond)
	if frames != 1 || ticks != 2 {
		t.Fatalf("frame-system SetTimeScale(2): frames=%d ticks=%d, want 1/2 (scale applies to the same call's contribution)", frames, ticks)
	}
}

func TestFixedPhaseControlChangeDoesNotInterruptCurrentAdvance(t *testing.T) {
	// The paused check happens once before the tick loop, so a Pause in the
	// first fixed tick cannot stop the queued second.
	g := newTestGame(t, WithFixedTPS(4), WithMaxFrameTime(time.Second))
	var ticks int
	pausedInTick := false
	g.Schedule().Tick.Update.System("pauser", core.Func(func(*core.Context) {
		ticks++
		if !pausedInTick {
			pausedInTick = true
			g.Pause()
		}
	}))

	advanceTestGame(t, g, 500*time.Millisecond)
	if ticks != 2 {
		t.Fatalf("pause set during first fixed tick: ticks=%d, want 2 (catch-up not interrupted)", ticks)
	}
	advanceTestGame(t, g, 500*time.Millisecond)
	if ticks != 2 {
		t.Fatalf("later advance while paused: ticks=%d, want still 2", ticks)
	}
}

func TestTimeScaleChangePreservesRemainder(t *testing.T) {
	g := newTestGame(t, WithFixedTPS(4))
	var ticks int
	g.Schedule().Tick.Update.System("tick counter", core.Func(func(*core.Context) { ticks++ }))
	if err := g.SetTimeScale(0.5); err != nil {
		t.Fatal(err)
	}
	advanceTestGame(t, g, 250*time.Millisecond)
	if ticks != 0 {
		t.Fatalf("half speed: ticks = %d, want 0", ticks)
	}
	checkAlpha(t, g, 0.5)
	if err := g.SetTimeScale(2); err != nil {
		t.Fatal(err)
	}
	advanceTestGame(t, g, 125*time.Millisecond)
	if ticks != 1 {
		t.Fatalf("double speed: ticks = %d, want 1", ticks)
	}
	checkAlpha(t, g, 0.5)
	advanceTestGame(t, g, 125*time.Millisecond)
	if ticks != 2 {
		t.Fatalf("double speed next frame: ticks = %d, want 2", ticks)
	}
	checkAlpha(t, g, 0.5)
}

type advancePing struct{ N uint64 }

func TestAdvanceFollowsReplacedHub(t *testing.T) {
	g := newTestGame(t, WithFixedTPS(4))
	var n uint64
	var got []uint64
	g.Schedule().Tick.Update.System("ping", core.Func(func(ctx *core.Context) {
		n++
		hub := core.Must(ctx.World.Resource[*signal.Hub]())
		hub.Emit(advancePing{N: n})
	}))
	g.Schedule().Tick.Resolve.System("observe", core.Func(func(ctx *core.Context) {
		hub := core.Must(ctx.World.Resource[*signal.Hub]())
		reader := hub.NewReader[advancePing]()
		for {
			p, ok := reader.Next()
			if !ok {
				break
			}
			got = append(got, p.N)
		}
	}))
	advanceTestGame(t, g, 250*time.Millisecond)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("first advance pings = %v, want [1]", got)
	}

	newHub := signal.NewHub()
	if err := g.World().ReplaceResource(newHub); err != nil {
		t.Fatal(err)
	}
	advanceTestGame(t, g, 250*time.Millisecond)
	advanceTestGame(t, g, 250*time.Millisecond)
	if len(got) != 3 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("after ReplaceResource pings = %v, want [1 2 3] (each tick batch expired)", got)
	}
}
