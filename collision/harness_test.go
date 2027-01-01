package collision

import (
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/signal"
)

// mustPanic asserts that fn panics with a message naming call.
func mustPanic(t *testing.T, call string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Errorf("%s should panic", call)
			return
		}
		switch v := r.(type) {
		case string:
			if !strings.Contains(v, call) {
				t.Errorf("panic = %v, want a message naming %q", r, call)
			}
		case error:
			if !strings.Contains(v.Error(), call) {
				t.Errorf("panic = %v, want an error naming %q", r, call)
			}
		default:
			t.Errorf("panic = %v (%T), want a string or error naming %q", r, r, call)
		}
	}()
	fn()
}

type collisionharness struct {
	world           *core.World
	ctx             *core.Context
	collisionSystem core.System
	globalSystem    core.System
}

func newCollisionHarness(t *testing.T) *collisionharness {
	t.Helper()
	world := newCollisionWorld(t)
	ctx := &core.Context{World: world, Tick: 0}
	collisionSystem := NewCollisionSystem()
	globalSystem := core.NewTransformPropagationSystem()
	collisionSystem.Init(world)
	globalSystem.Init(world)
	return &collisionharness{
		world:           world,
		ctx:             ctx,
		collisionSystem: collisionSystem,
		globalSystem:    globalSystem,
	}
}

func (h *collisionharness) step(beforeResolve func()) {
	h.world.AdvanceTick()
	h.ctx.Tick++
	if beforeResolve != nil {
		beforeResolve()
	}
	h.globalSystem.Run(h.ctx)
	h.collisionSystem.Run(h.ctx)
}

func tick(t *testing.T, h *collisionharness, beforeResolve func()) {
	t.Helper()
	h.step(beforeResolve)
}

// newCollisionWorld returns a world with the signal hub the collision
// system resolves.
func newCollisionWorld(t *testing.T) *core.World {
	t.Helper()
	world := core.NewWorld()
	world.Provide(func(*core.World) (*Queries, error) {
		return NewQueries()
	})
	world.Provide(func(*core.World) (*signal.Hub, error) {
		return signal.NewHub(), nil
	})
	return world
}
