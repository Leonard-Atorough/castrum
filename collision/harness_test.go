package collision

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/signal"
)

type collisionharness struct {
	world           *core.World
	ctx             *core.Context
	collisionSystem core.SystemFunc
	globalSystem    core.SystemFunc
}

func newCollisionHarness(t *testing.T) *collisionharness {
	t.Helper()
	world := newCollisionWorld(t)
	ctx := &core.Context{World: world, Tick: 0}
	return &collisionharness{
		world:           world,
		ctx:             ctx,
		collisionSystem: NewSystem(),
		globalSystem:    core.UpdateGlobalTransformSystem(),
	}
}

func (h *collisionharness) step(beforeResolve func()) error {
	h.world.AdvanceTick()
	h.ctx.Tick++
	if beforeResolve != nil {
		beforeResolve()
	}
	if err := h.globalSystem(h.ctx); err != nil {
		return err
	}
	return h.collisionSystem(h.ctx)
}

func tick(t *testing.T, h *collisionharness, beforeResolve func()) {
	t.Helper()
	if err := h.step(beforeResolve); err != nil {
		t.Fatalf("collision tick %d: %v", h.ctx.Tick, err)
	}
}

// newCollisionWorld returns a world with the signal hub the collision
// system resolves.
func newCollisionWorld(t *testing.T) *core.World {
	t.Helper()
	world := core.NewWorld()
	if err := world.Provide(func(*core.World) (*Queries, error) {
		return NewQueries()
	}); err != nil {
		t.Fatalf("provide collision queries: %v", err)
	}
	if err := world.Provide(func(*core.World) (*signal.Hub, error) {
		return signal.NewHub(), nil
	}); err != nil {
		t.Fatalf("provide signal hub: %v", err)
	}
	return world
}
