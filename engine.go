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
	g.world.InsertResource[render.Window](render.NewStaticWindow(render.Viewport{
		LogicalWidth: 1280, LogicalHeight: 720,
		WindowWidth: 1280, WindowHeight: 720,
	}))

	sim := gametime.NewSimulation(options.fixedDT)
	g.world.InsertResource(sim)
	g.sim = sim

	// The runner overwrites the snapshot resource before each Advance. The
	// zero value reads as no input until the first poll.
	g.world.InsertResource(&input.Snapshot{})

	real := gametime.NewReal(options.MaxFrameTime)
	g.world.InsertResource(real)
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
	g.world.InsertProtectedResource(loader)
	g.world.InsertProtectedResource(codecs)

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
	g.world.InsertResource(reg)

	tick, frame := g.schedule.Tick, g.schedule.Frame
	tick.Prepare.System(core.PrevTransformSystemName, core.UpdatePrevTransformSystem())
	tick.Resolve.System(render.CameraFollowSystemName, render.CameraFollowSystem)
	tick.Resolve.System(
		core.HierarchyPropagationSystemName,
		core.NewTransformPropagationSystem(),
	).After(render.CameraFollowSystemName)

	scheduler := gametime.NewScheduler(g.world)
	g.world.InsertResource(scheduler)
	tick.Prepare.System(gametime.SchedulerSystemName, scheduler.System())

	g.world.InsertResource(gametime.NewGroups())
	tick.Prepare.System(gametime.TimerSystemName, gametime.NewTimerSystem())
	tick.Update.System(animation.SystemName, animation.Animate)
	g.world.ProvideEager(func(*core.World) (*collision.Queries, error) {
		return collision.NewQueries()
	})
	tick.Resolve.System(collision.SystemName, collision.NewSystem()).After(core.HierarchyPropagationSystemName)

	hub := signal.NewHub()
	g.world.InsertResource(hub)
	frame.Present.System(text.LayoutSystemName, text.LayoutSystem)

	panel := debug.NewPanel()
	g.world.InsertResource(panel)

	mixer := audio.NewMixer()
	g.world.InsertResource(mixer)
	g.world.InsertResource(&audio.Listener{})
	backend := &audio.Backend{}
	g.world.InsertResource(backend)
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

	g.world.InsertResource[input.Actions](am)
	g.world.InsertResource[input.Edges](am)

	g.schedule.Frame.Prepare.System(input.FrameSystemName, input.NewFrameSystem(am))
	g.schedule.Tick.Prepare.System(input.TickSystemName, input.NewTickSystem(am))
	return nil
}
