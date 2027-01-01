package castrum

import (
	"math"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/gametime"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/schedule"
	"github.com/Leonard-Atorough/castrum/signal"
)

// Game owns the world, configuration, and system schedules for a game.
// A runner drives the platform loop and supplies the window, draw surface,
// and input.
//
// Call Game methods and access its world and context only from the thread
// that runs its systems.
type Game struct {
	opts     Options
	world    *core.World
	ctx      core.Context
	schedule *schedule.Schedule

	mainCamera core.Entity

	// Cross-feature ordering refs
	stateStartupRef schedule.Ref
	sceneStartupRef schedule.Ref

	acc   time.Duration
	state lifecycle

	sim  *gametime.Simulation
	real *gametime.Real
}

// lifecycle tracks startup and run separately so embedders can run startup
// phases without a runner.
type lifecycle uint8

const (
	lifecycleStartupBegun lifecycle = 1 << iota
	lifecycleRunBegun
	lifecycleQuitRequested
)

func (l lifecycle) has(flag lifecycle) bool { return l&flag != 0 }

// New creates a [Game] with default options overridden by opts. It panics
// if the configuration is invalid or game initialization fails.
func New(opts ...option) *Game {
	g, err := newGame(opts...)
	if err != nil {
		panic(err)
	}
	return g
}

func newGame(opts ...option) (*Game, error) {
	options := defaultOptions()
	for _, o := range opts {
		o.apply(&options)
	}
	if err := options.finalize(); err != nil {
		return nil, err
	}
	g := &Game{
		opts:     options,
		world:    core.NewWorld(),
		schedule: schedule.New(),
	}
	g.ctx.World = g.world

	if err := g.wireEngine(&options); err != nil {
		return nil, err
	}

	// User resources apply after engine resources and before features, so
	// feature systems can rely on them.
	for _, register := range options.resources {
		register(g.world)
	}

	if options.InputBindings != nil {
		if err := g.wireInput(options.InputBindings, options.InputDeadzone); err != nil {
			return nil, err
		}
	}

	// Features are applied in registration order: the order options were
	// passed to New decides the order their systems are registered in. Input
	// wiring runs first so feature systems in the same phases see fresh
	// actions. State features always apply before scene features so the
	// scene startup system can order after the state startup system.
	for _, f := range options.features {
		if f.name == "scenes" {
			continue
		}
		if err := f.enable(g, &options); err != nil {
			return nil, errs.Wrapf("castrum", "newGame", err, "enable %s", f.name)
		}
	}
	for _, f := range options.features {
		if f.name != "scenes" {
			continue
		}
		if err := f.enable(g, &options); err != nil {
			return nil, errs.Wrapf("castrum", "newGame", err, "enable %s", f.name)
		}
	}

	// The engine's default camera yields to user-spawned primary cameras.
	camera, err := render.SpawnEngineCamera(g.world)
	if err != nil {
		return nil, errs.Wrapf("castrum", "newGame", err, "spawn main camera")
	}
	g.mainCamera = camera
	return g, nil
}

// Options returns a shallow copy of the game's configuration.
func (g *Game) Options() Options {
	return g.opts
}

// World returns the game's [core.World].
func (g *Game) World() *core.World {
	return g.world
}

// MainCamera returns the default camera created by [New], positioned at the
// world origin with zoom 1. Set its [core.Transform] to move it. A user-spawned
// primary camera takes precedence.
func (g *Game) MainCamera() core.Entity {
	return g.mainCamera
}

// Schedule returns the game's system registrations. Set up stages before
// Startup or the first Advance. To apply later edits, explicitly compose again.
//
// Engine systems are registered by [New] before user systems, and systems
// within a stage run in registration order, so user systems need no explicit
// constraints to run after them. To run before an engine system in the same
// stage, register in an earlier stage instead.
func (g *Game) Schedule() *schedule.Schedule { return g.schedule }

func (g *Game) ensurePlan() error {
	if g.schedule.Plan() != nil {
		return nil
	}
	_, err := g.schedule.Compose()
	return err
}

// Startup runs the Startup stage once, after resolving eager resources. Runners call
// it before entering the platform loop. A second call returns an error, even
// if the first call failed.
func (g *Game) Startup() error {
	if g.state.has(lifecycleStartupBegun) {
		return errs.Newf("castrum", "Game.Startup", "already ran")
	}
	g.state |= lifecycleStartupBegun
	if err := g.world.ResolveEager(); err != nil {
		return err
	}
	if err := g.ensurePlan(); err != nil {
		return err
	}
	g.schedule.Startup.Run(&g.ctx)
	return nil
}

// Advance runs Frame.Prepare, the fixed ticks due, then Frame.Present. Frame
// systems receive elapsed capped by [WithMaxFrameTime]; fixed systems receive
// the tick interval. Pausing in Frame.Prepare skips ticks but not presentation.
// Excess ticks beyond [WithMaxTicksPerFrame] are discarded. Advance composes
// the schedule if needed but does not run Startup.
func (g *Game) Advance(elapsed time.Duration) error {
	if err := g.ensurePlan(); err != nil {
		return err
	}

	hub, ok := g.world.Resource[*signal.Hub]()
	if !ok {
		return errs.Newf("castrum", "Game.Advance", "resolve signal hub resource")
	}
	g.real.Delta = elapsed
	g.real.Elapsed += elapsed
	if elapsed > g.real.MaxFrameTime {
		elapsed = g.real.MaxFrameTime
	}
	g.real.Frame++
	g.ctx.DeltaTime = elapsed
	hub.BeginFrame()
	defer hub.EndFrame()
	g.schedule.Frame.Prepare.Run(&g.ctx)
	if !g.sim.Paused {
		if err := g.advanceTicks(hub, elapsed); err != nil {
			return err
		}
	}
	g.ctx.DeltaTime = elapsed
	hub.BeginFrame()
	g.schedule.Frame.Present.Run(&g.ctx)
	return nil
}

func (g *Game) advanceTicks(hub *signal.Hub, elapsed time.Duration) error {
	contribution := elapsed
	if g.sim.Scale != 1 {
		scaled := float64(elapsed) * g.sim.Scale
		if math.IsNaN(scaled) || math.IsInf(scaled, 0) ||
			scaled >= -float64(math.MinInt64) || scaled < float64(math.MinInt64) {
			return errs.Newf("castrum", "Game.advanceTicks", "scaled elapsed time %v is not representable", scaled)
		}
		contribution = time.Duration(scaled)
	}
	if contribution > 0 && g.acc > math.MaxInt64-contribution ||
		contribution < 0 && g.acc < math.MinInt64-contribution {
		return errs.Newf("castrum", "Game.advanceTicks", "simulation accumulator overflow adding %v", contribution)
	}
	g.acc += contribution
	ticked := 0
	for g.acc >= g.sim.Delta {
		g.sim.Tick++
		g.ctx.Tick = g.sim.Tick
		// Keep the world's change tick in step with the simulation tick so
		// change-detection stamps are comparable with Context.Tick.
		g.world.AdvanceTick()
		g.ctx.DeltaTime = g.sim.Delta
		hub.BeginTick()
		tick := g.schedule.Tick
		for _, stage := range [...]*schedule.Stage{tick.Prepare, tick.Update, tick.Resolve, tick.Complete} {
			stage.Run(&g.ctx)
		}
		hub.EndTick()
		g.acc -= g.sim.Delta
		ticked++
		if ticked >= g.opts.MaxTicksPerFrame {
			g.acc = 0 // drop the backlog rather than spiral
			break
		}
	}
	return nil
}

// Alpha returns the fixed-loop remainder as a fraction of the tick interval
// for render interpolation.
func (g *Game) Alpha() float64 {
	return float64(g.acc) / float64(g.sim.Delta)
}

// Frame returns the number of frames advanced by [Game.Advance].
func (g *Game) Frame() uint64 {
	return g.real.Frame
}

// Pause suspends fixed updates and preserves the accumulated time.
//
// No time is added toward fixed ticks while paused. Frame updates and
// audio continue, and [Game.TimeScale] is unchanged.
// See [Game.Advance] for when the change takes effect.
func (g *Game) Pause() {
	g.sim.Pause()
}

// Resume re-enables fixed updates after [Game.Pause]; see [Game.Advance] for timing.
func (g *Game) Resume() {
	g.sim.Resume()
}

// Paused reports whether fixed updates are stopped by [Game.Pause].
func (g *Game) Paused() bool {
	return g.sim.Paused
}

// TimeScale returns the multiplier applied to the time accumulated toward
// fixed ticks: 0.5 is half speed, 2 is fast forward. The default is 1.
func (g *Game) TimeScale() float64 {
	return g.sim.Scale
}

// SetTimeScale sets the multiplier for elapsed time added toward fixed ticks.
//
// It returns an error and leaves the scale unchanged if scale is not positive
// and finite. Frame timing is unchanged.
// See [Game.Advance] for when the change takes effect.
func (g *Game) SetTimeScale(scale float64) error {
	if err := g.sim.SetScale(scale); err != nil {
		return errs.Wrap("castrum", "Game.SetTimeScale", err)
	}
	return nil
}

// Context returns the live context. Runners use it when running their draw
// systems; game code receives it as a system argument.
func (g *Game) Context() *core.Context {
	return &g.ctx
}

// Quit requests termination. The active runner observes it and stops.
func (g *Game) Quit() error {
	if g.state.has(lifecycleQuitRequested) {
		return nil
	}
	g.state |= lifecycleQuitRequested
	g.schedule.Shutdown.Run(&g.ctx)
	return nil
}

// Quitting reports whether [Game.Quit] was called.
func (g *Game) Quitting() bool {
	return g.state.has(lifecycleQuitRequested)
}

// BeginRun marks the game as started by a runner and returns an error on
// subsequent calls.
func (g *Game) BeginRun() error {
	if g.state.has(lifecycleRunBegun) {
		return errs.Newf("castrum", "Game.BeginRun", "called twice")
	}
	g.state |= lifecycleRunBegun
	return nil
}
