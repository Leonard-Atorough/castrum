package castrum

import (
	"github.com/Leonard-Atorough/castrum/animation"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/gametime"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/serialization"
	"github.com/Leonard-Atorough/castrum/signal"
	"github.com/Leonard-Atorough/castrum/text"
)

// wireEngine provides the engine-owned resources and registers the engine
// systems in their schedules.
func (g *Game) wireEngine(options *Options) error {
	// Provide a default static window until a runner replaces it.
	if err := g.world.InsertResource[render.Window](render.NewStaticWindow(render.Viewport{
		LogicalWidth: 1280, LogicalHeight: 720,
		WindowWidth: 1280, WindowHeight: 720,
	})); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "set static window")
	}

	sim := gametime.NewSimulation(options.fixedDT)
	if err := g.world.InsertResource(sim); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "set simulation time")
	}
	g.sim = sim

	// The runner overwrites the snapshot resource before each Advance. The
	// zero value reads as no input until the first poll.
	if err := g.world.InsertResource(&input.Snapshot{}); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert input snapshot")
	}

	real := gametime.NewReal(options.MaxFrameTime)
	if err := g.world.InsertResource(real); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert real time")
	}
	g.real = real

	codecs := options.AssetCodecs
	if codecs == nil {
		codecs = NewAssetCodecs()
	}
	loader, err := asset.NewLoader(builtin.WithFilesystem(options.Filesystem), asset.LoaderOptions{
		Codecs: codecs,
	})
	if err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "create asset loader")
	}
	if err := g.world.InsertProtectedResource(loader); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert asset loader")
	}
	if err := g.world.InsertProtectedResource(codecs); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert asset codecs")
	}

	reg := serialization.NewRegistry(g.world)
	if err := gametime.RegisterBlueprints(reg); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "engine blueprints")
	}
	if err := registerEngine(reg); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "engine components")
	}
	if err := registerAssets(reg); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "engine assets")
	}
	if err := g.world.InsertResource(reg); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert blueprint registry")
	}

	tick, frame := g.schedule.Tick, g.schedule.Frame
	tick.Prepare.System(core.PrevTransformSystemName, core.UpdatePrevTransformSystem())
	tick.Resolve.System(
		core.GlobalTransformSystemName,
		core.UpdateGlobalTransformSystem(),
	).After(render.CameraFollowSystemName)
	tick.Resolve.System(
		core.HierarchyPropagationSystemName,
		core.NewTransformPropagationSystem(),
	).After(core.GlobalTransformSystemName).Before(collision.SystemName)

	scheduler := gametime.NewScheduler(g.world)
	if err := g.world.InsertResource(scheduler); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert scheduler")
	}
	tick.Prepare.System(gametime.SchedulerSystemName, scheduler.System())

	if err := g.world.InsertResource(gametime.NewGroups()); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert timer groups")
	}
	tick.Prepare.System(gametime.TimerSystemName, gametime.NewTimerSystem())
	tick.Update.System(animation.SystemName, animation.Animate)
	if err := g.world.ProvideEager(func(*core.World) (*collision.Queries, error) {
		return collision.NewQueries()
	}); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "provide collision queries")
	}
	tick.Resolve.System(collision.SystemName, collision.NewSystem()).After(core.GlobalTransformSystemName)
	tick.Resolve.System(render.CameraFollowSystemName, render.CameraFollowSystem)

	hub := signal.NewHub()
	if err := g.world.InsertResource(hub); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert signal hub")
	}
	frame.Present.System("engine.text-layout", text.TextLayoutSystem)

	panel := debug.NewPanel()
	if err := g.world.InsertResource(panel); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert debug panel")
	}

	mixer := audio.NewMixer()
	if err := g.world.InsertResource(mixer); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert audio mixer")
	}
	if err := g.world.InsertResource(&audio.Listener{}); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert audio listener")
	}
	backend := &audio.Backend{}
	if err := g.world.InsertResource(backend); err != nil {
		return errs.Wrapf("castrum", "Game.wireEngine", err, "insert audio backend")
	}
	reconciler := audio.NewAudioSystem(nil)
	attached := false
	// Capture the controller during preparation; reconcile playback in presentation.
	frame.Prepare.System("engine.audio-prepare", func(*core.Context) error {
		if controller := backend.Controller(); !attached && controller != nil {
			reconciler = audio.NewAudioSystem(controller)
			attached = true
		}
		return nil
	})
	frame.Present.System(audio.SystemName, func(ctx *core.Context) error {
		return reconciler(ctx)
	})
	return nil
}

// wireInput provides the action map and registers the engine's input
// systems first in their schedules, so feature and user systems in those
// phases see fresh actions.
func (g *Game) wireInput(bindings input.Bindings, deadzone float64) error {
	am, err := input.New(bindings, deadzone)
	if err != nil {
		return errs.Wrapf("castrum", "Game.wireInput", err, "input bindings")
	}

	if err := g.world.InsertResource[input.Actions](am); err != nil {
		return errs.Wrapf("castrum", "Game.wireInput", err, "insert action map")
	}
	if err := g.world.InsertResource[input.Edges](am); err != nil {
		return errs.Wrapf("castrum", "Game.wireInput", err, "insert input edges")
	}

	g.schedule.Frame.Prepare.System(input.FrameSystemName, input.NewFrameSystem(am))
	g.schedule.Tick.Prepare.System(input.TickSystemName, input.NewTickSystem(am))
	return nil
}
