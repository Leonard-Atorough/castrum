package castrum

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum/animation"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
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
		return fmt.Errorf("castrum: castrum: Game.wireEngine: set static window: %w", err)
	}

	sim := gametime.NewSimulation(options.fixedDT)
	if err := g.world.InsertResource(sim); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: set simulation time: %w", err)
	}
	g.sim = sim

	// The runner overwrites the snapshot resource before each Advance. The
	// zero value reads as no input until the first poll.
	if err := g.world.InsertResource(&input.Snapshot{}); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert input snapshot: %w", err)
	}

	real := gametime.NewReal(options.MaxFrameTime)
	if err := g.world.InsertResource(real); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert real time: %w", err)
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
		return fmt.Errorf("castrum: castrum: Game.wireEngine: create asset loader: %w", err)
	}
	if err := g.world.InsertProtectedResource(loader); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert asset loader: %w", err)
	}
	if err := g.world.InsertProtectedResource(codecs); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert asset codecs: %w", err)
	}

	reg := serialization.NewRegistry(g.world)
	if err := gametime.RegisterBlueprints(reg); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: engine blueprints: %w", err)
	}
	if err := registerEngine(reg); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: engine components: %w", err)
	}
	if err := registerAssets(reg); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: engine assets: %w", err)
	}
	if err := g.world.InsertResource(reg); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert blueprint registry: %w", err)
	}

	tick, frame := g.schedule.Tick, g.schedule.Frame
	tick.Prepare.System(core.PrevTransformSystemName, core.UpdatePrevTransformSystem())
	tick.Resolve.System(
		core.GlobalTransformSystemName,
		core.UpdateGlobalTransformSystem(),
	).After(render.CameraFollowSystemName)

	scheduler := gametime.NewScheduler(g.world)
	if err := g.world.InsertResource(scheduler); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert scheduler: %w", err)
	}
	tick.Prepare.System(gametime.SchedulerSystemName, scheduler.System())

	if err := g.world.InsertResource(gametime.NewGroups()); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert timer groups: %w", err)
	}
	tick.Prepare.System(gametime.TimerSystemName, gametime.NewTimerSystem())
	tick.Update.System(animation.SystemName, animation.Animate)
	if err := g.world.ProvideEager(func(*core.World) (*collision.Queries, error) {
		return collision.NewQueries()
	}); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: provide collision queries: %w", err)
	}
	tick.Resolve.System(collision.SystemName, collision.NewSystem()).After(core.GlobalTransformSystemName)
	tick.Resolve.System(render.CameraFollowSystemName, render.CameraFollowSystem)

	hub := signal.NewHub()
	if err := g.world.InsertResource(hub); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert signal hub: %w", err)
	}
	g.hub = hub
	frame.Present.System("engine.text-layout", text.TextLayoutSystem)

	panel := debug.NewPanel()
	if err := g.world.InsertResource(panel); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert debug panel: %w", err)
	}

	mixer := audio.NewMixer()
	if err := g.world.InsertResource(mixer); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert audio mixer: %w", err)
	}
	if err := g.world.InsertResource(&audio.Listener{}); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert audio listener: %w", err)
	}
	backend := &audio.Backend{}
	if err := g.world.InsertResource(backend); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireEngine: insert audio backend: %w", err)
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
		return fmt.Errorf("castrum: castrum: Game.wireInput: input bindings: %w", err)
	}

	if err := g.world.InsertResource[input.Actions](am); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireInput: insert action map: %w", err)
	}
	if err := g.world.InsertResource[input.Edges](am); err != nil {
		return fmt.Errorf("castrum: castrum: Game.wireInput: insert input edges: %w", err)
	}

	g.schedule.Frame.Prepare.System(input.FrameSystemName, input.NewFrameSystem(am))
	g.schedule.Tick.Prepare.System(input.TickSystemName, input.NewTickSystem(am))
	return nil
}
