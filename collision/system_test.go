package collision

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/signal"
)

func tick(t *testing.T, world *core.World, sys core.SystemFunc) {
	t.Helper()
	if err := sys(tickCtx(world, 0)); err != nil {
		t.Fatalf("collision tick: %v", err)
	}
	// Writes made after a tick land in the next tick, where the following
	// sync observes them: the engine runs writers after the previous tick's
	// sync, and change stamps must be newer than the previous pass's tick.
	world.AdvanceTick()
}

// tickCtx advances the world's change tick like the engine loop does once per
// fixed update, then returns the context for that tick. Change-driven collision
// sync relies on this ordering: writes stamp at the advanced tick and are
// observed by the sync pass in the same tick, run after the writers.
func tickCtx(world *core.World, tick uint64) *core.Context {
	world.AdvanceTick()
	return &core.Context{World: world, Tick: tick}
}

// advanceTick advances the world and ctx in place, without allocating, for
// measured loops that must keep the context out of the allocation count.
func advanceTick(world *core.World, ctx *core.Context) {
	world.AdvanceTick()
	ctx.Tick++
}

func contactsOf(t *testing.T, world *core.World, entity core.Entity) Contacts {
	t.Helper()
	contacts, ok := entity.Component[Contacts](world)
	if !ok {
		t.Fatalf("entity %d has no Contacts", entity.ID())
	}
	return contacts
}

// playerAndWall spawns a circle collider at the origin and a rect
// collider covering world x [1, 3]: the pair overlaps with the circle
// penetrating the rect's near edge by exactly one unit.
func playerAndWall(t *testing.T, world *core.World) (player, wall core.Entity) {
	t.Helper()
	playerCollider, err := NewCollider(Circle{Radius: 2})
	if err != nil {
		t.Fatal(err)
	}
	wallCollider, err := NewCollider(Box{Min: geom.Vector2{X: 1, Y: -2}, Max: geom.Vector2{X: 3, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	player, err = world.NewEntity(core.Transform{}, playerCollider)
	if err != nil {
		t.Fatal(err)
	}
	wall, err = world.NewEntity(core.Transform{}, wallCollider)
	if err != nil {
		t.Fatal(err)
	}
	return player, wall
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

func TestSystem_ContactLifecycle(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)

	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	wallContacts := contactsOf(t, world, wall)
	if len(playerContacts.Current) != 1 || len(playerContacts.Previous) != 0 {
		t.Fatalf("tick 1 player contacts = %v / %v, want enter", playerContacts.Current, playerContacts.Previous)
	}
	if len(wallContacts.Current) != 1 || len(wallContacts.Previous) != 0 {
		t.Fatalf("tick 1 wall contacts = %v / %v, want enter", wallContacts.Current, wallContacts.Previous)
	}

	playerHit := playerContacts.Current[0]
	wallHit := wallContacts.Current[0]
	if playerHit.Other != wall || wallHit.Other != player {
		t.Fatalf("contact others = %d / %d", playerHit.Other, wallHit.Other)
	}
	if math.Abs(playerHit.Penetration-1) > 1e-9 {
		t.Errorf("penetration = %v, want 1", playerHit.Penetration)
	}
	if playerHit.Normal != (geom.Vector2{X: 1, Y: 0}) || wallHit.Normal != (geom.Vector2{X: -1, Y: 0}) {
		t.Errorf("normals = %v / %v, want (1, 0) and (-1, 0)", playerHit.Normal, wallHit.Normal)
	}
	if playerHit.Point != (geom.Vector2{X: 1, Y: 0}) {
		t.Errorf("point = %v, want (1, 0)", playerHit.Point)
	}

	tick(t, world, sys)
	playerContacts = contactsOf(t, world, player)
	if len(playerContacts.Current) != 1 || len(playerContacts.Previous) != 1 {
		t.Fatalf("tick 2 player contacts = %v / %v, want stay", playerContacts.Current, playerContacts.Previous)
	}
	if !slices.Equal(playerContacts.Current, playerContacts.Previous) {
		t.Errorf("stay contact changed across an unchanged tick: %v vs %v", playerContacts.Current, playerContacts.Previous)
	}

	if err := player.SetComponent(world, core.Transform{Position: geom.Vector2{X: 10, Y: 0}}); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	playerContacts = contactsOf(t, world, player)
	wallContacts = contactsOf(t, world, wall)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Fatalf("tick 3 player contacts = %v / %v, want exit", playerContacts.Current, playerContacts.Previous)
	}
	if len(wallContacts.Current) != 0 || len(wallContacts.Previous) != 1 {
		t.Fatalf("tick 3 wall contacts = %v / %v, want exit", wallContacts.Current, wallContacts.Previous)
	}

	tick(t, world, sys)
	playerContacts = contactsOf(t, world, player)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 0 {
		t.Fatalf("tick 4 player contacts = %v / %v, want empty", playerContacts.Current, playerContacts.Previous)
	}
}

func TestSystem_AttachesContactsToColliders(t *testing.T) {
	for _, active := range []bool{true, false} {
		t.Run(fmt.Sprint(active), func(t *testing.T) {
			world := newCollisionWorld(t)
			sys := NewSystem()
			player, _ := playerAndWall(t, world)
			if err := player.Update(world, func(c *Collider) { c.Active = active }); err != nil {
				t.Fatal(err)
			}
			if player.HasComponent[Contacts](world) {
				t.Fatal("test setup: entity should not have Contacts before the first tick")
			}
			tick(t, world, sys)
			if !player.HasComponent[Contacts](world) {
				t.Fatal("collision system should attach Contacts even to inactive colliders with transforms")
			}
		})
	}
}

func TestSystem_LayerMaskFiltering(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)

	// One-sided masks do not collide: the wall sits on layer 1 and
	// listens only to layer 1, while the player lives on layer 0.
	collider, _ := wall.Component[Collider](world)
	collider.Layers = 1 << 1
	collider.Mask = 1 << 1
	if err := wall.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}

	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	wallContacts := contactsOf(t, world, wall)
	if len(playerContacts.Current) != 0 {
		t.Errorf("layer 0 player should not contact a wall deaf to layer 0, got %v", playerContacts.Current)
	}
	if len(wallContacts.Current) != 0 {
		t.Errorf("wall deaf to layer 0 should have no contacts, got %v", wallContacts.Current)
	}
}

func TestSystem_TriggerFlagInContacts(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)

	collider, _ := player.Component[Collider](world)
	collider.Trigger = true
	if err := player.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}

	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	wallContacts := contactsOf(t, world, wall)
	if len(playerContacts.Current) != 1 || !playerContacts.Current[0].Trigger {
		t.Fatalf("trigger pair should record a trigger contact, got %v", playerContacts.Current)
	}
	if len(wallContacts.Current) != 1 || !wallContacts.Current[0].Trigger {
		t.Fatalf("the trigger flag mirrors to the partner, got %v", wallContacts.Current)
	}
}

func TestSystem_InactiveColliderStopsColliding(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)

	tick(t, world, sys)
	if len(contactsOf(t, world, player).Current) != 1 {
		t.Fatal("test setup: pair should be colliding")
	}

	collider, _ := player.Component[Collider](world)
	collider.Active = false
	if err := player.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}

	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	wallContacts := contactsOf(t, world, wall)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Fatalf("inactive player contacts = %v / %v, want exit", playerContacts.Current, playerContacts.Previous)
	}
	if len(wallContacts.Current) != 0 || len(wallContacts.Previous) != 1 {
		t.Fatalf("wall contacts = %v / %v, want exit", wallContacts.Current, wallContacts.Previous)
	}
}

// The enter arrives through the dirty-proxy path of the spatial index.
func TestSystem_MovingColliderEntersNewPair(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()

	playerCollider, err := NewCollider(Circle{Radius: 2})
	if err != nil {
		t.Fatal(err)
	}
	wallCollider, err := NewCollider(Box{Min: geom.Vector2{X: 1, Y: -2}, Max: geom.Vector2{X: 3, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	player, err := world.NewEntity(core.Transform{Position: geom.Vector2{X: 50, Y: 0}}, playerCollider)
	if err != nil {
		t.Fatal(err)
	}
	wall, err := world.NewEntity(core.Transform{}, wallCollider)
	if err != nil {
		t.Fatal(err)
	}

	tick(t, world, sys)
	if got := contactsOf(t, world, player).Current; len(got) != 0 {
		t.Fatalf("separated pair should not contact, got %v", got)
	}

	if err := player.SetComponent(world, core.Transform{Position: geom.Vector2{X: 0, Y: 0}}); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	if len(playerContacts.Current) != 1 || len(playerContacts.Previous) != 0 {
		t.Fatalf("moved-in player contacts = %v / %v, want enter", playerContacts.Current, playerContacts.Previous)
	}
	if playerContacts.Current[0].Other != wall {
		t.Errorf("contact other = %d, want wall %d", playerContacts.Current[0].Other, wall.ID())
	}
}

func TestSystem_ContactsSortedByOther(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()

	playerCollider, err := NewCollider(Circle{Radius: 10})
	if err != nil {
		t.Fatal(err)
	}
	player, err := world.NewEntity(core.Transform{}, playerCollider)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		wallCollider, err := NewCollider(Circle{Radius: 2})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := world.NewEntity(
			core.Transform{Position: geom.Vector2{X: float64(i + 1), Y: 0}},
			wallCollider,
		); err != nil {
			t.Fatal(err)
		}
	}

	tick(t, world, sys)
	playerContacts := contactsOf(t, world, player)
	if len(playerContacts.Current) != 3 {
		t.Fatalf("player contacts = %v, want 3", playerContacts.Current)
	}
	for i := 1; i < len(playerContacts.Current); i++ {
		if playerContacts.Current[i-1].Other.ID() >= playerContacts.Current[i].Other.ID() {
			t.Errorf("contacts not sorted by Other: %v", playerContacts.Current)
			break
		}
	}
}

func TestSystem_RemovedColliderClearsContacts(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)

	tick(t, world, sys)
	if len(contactsOf(t, world, player).Current) != 1 {
		t.Fatal("test setup: pair should be colliding")
	}

	if err := wall.RemoveComponent[Collider](world); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	if _, ok := wall.Component[Contacts](world); ok {
		t.Error("removed collider should have no Contacts left")
	}
	playerContacts := contactsOf(t, world, player)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Errorf("player contacts = %v / %v, want the exit edge", playerContacts.Current, playerContacts.Previous)
	}
}

func TestSystem_GeometryAndFilterChanges(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Collider, *core.Transform)
		hit    bool
	}{
		{name: "position", change: func(_ *Collider, tr *core.Transform) { tr.Position.X = 10 }},
		{name: "rotation", change: func(_ *Collider, tr *core.Transform) { tr.Rotation = math.Pi / 2 }},
		{name: "shape", change: func(c *Collider, _ *core.Transform) { c.Shape = Circle{Radius: 0.5} }},
		{name: "shape type", change: func(c *Collider, _ *core.Transform) {
			c.Shape = Box{Min: geom.Vector2{X: -0.5, Y: -0.5}, Max: geom.Vector2{X: 0.5, Y: 0.5}}
		}},
		{name: "offset", change: func(c *Collider, _ *core.Transform) { c.Offset.Y = 10 }},
		{name: "mask", change: func(c *Collider, _ *core.Transform) { c.Mask = 0 }},
		{name: "layers", change: func(c *Collider, _ *core.Transform) { c.Layers = 0 }},
		{name: "trigger", hit: true, change: func(c *Collider, _ *core.Transform) { c.Trigger = true }},
		{name: "ignored scale and transform offset", hit: true, change: func(_ *Collider, tr *core.Transform) {
			tr.Scale = geom.Vector2{X: 10, Y: 0.1}
			tr.Offset.X = 100
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := newCollisionWorld(t)
			sys := newSystem()
			player, wall := playerAndWall(t, world)
			if test.name == "rotation" {
				if err := player.Update(world, func(c *Collider) { c.Offset.Y = 2 }); err != nil {
					t.Fatal(err)
				}
			}
			tick(t, world, sys.Update)
			original := contactsOf(t, world, player).Current[0]
			collider, _ := player.Component[Collider](world)
			transform, _ := player.Component[core.Transform](world)
			test.change(&collider, &transform)
			if err := player.SetComponent(world, collider); err != nil {
				t.Fatal(err)
			}
			if err := player.SetComponent(world, transform); err != nil {
				t.Fatal(err)
			}
			tick(t, world, sys.Update)
			for _, entity := range []core.Entity{player, wall} {
				c := contactsOf(t, world, entity)
				if (len(c.Current) == 1) != test.hit || len(c.Previous) != 1 {
					t.Fatalf("contacts = %v / %v, want hit %v and previous contact", c.Current, c.Previous, test.hit)
				}
			}
			if got := contactsOf(t, world, player).Previous[0]; got != original {
				t.Fatalf("previous contact overwritten: got %v, want %v", got, original)
			}
			tick(t, world, sys.Update)
			if !test.hit {
				c := contactsOf(t, world, player)
				if len(c.Current) != 0 || len(c.Previous) != 0 {
					t.Fatalf("exit did not clear: %v", c)
				}
			}
		})
	}
}

func TestSystem_ReactivationAndComponentLifecycle(t *testing.T) {
	for _, action := range []string{"inactive", "collider removed", "transform removed", "destroyed"} {
		t.Run(action, func(t *testing.T) {
			world := newCollisionWorld(t)
			sys := newSystem()
			player, wall := playerAndWall(t, world)
			if action == "transform removed" {
				if err := wall.RemoveComponent[core.Transform](world); err != nil {
					t.Fatal(err)
				}
				tick(t, world, sys.Update)
				if wall.HasComponent[Contacts](world) || len(sys.contacts) != 0 {
					t.Fatal("collider without transform received contact state")
				}
				if err := wall.AddComponent(world, core.Transform{}); err != nil {
					t.Fatal(err)
				}
			}
			tick(t, world, sys.Update)
			for _, entity := range []core.Entity{player, wall} {
				c := contactsOf(t, world, entity)
				if len(c.Current) != 1 || len(c.Previous) != 0 {
					t.Fatalf("want initial enter, got %v", c)
				}
			}
			tick(t, world, sys.Update)
			collider, _ := wall.Component[Collider](world)
			transform, _ := wall.Component[core.Transform](world)
			var err error
			switch action {
			case "inactive":
				off := collider
				off.Active = false
				err = wall.SetComponent(world, off)
			case "collider removed":
				err = wall.RemoveComponent[Collider](world)
			case "transform removed":
				err = wall.RemoveComponent[core.Transform](world)
			case "destroyed":
				err = world.DestroyEntity(wall)
			}
			if err != nil {
				t.Fatal(err)
			}
			tick(t, world, sys.Update)
			if action == "collider removed" || action == "transform removed" {
				if wall.HasComponent[Contacts](world) || sys.contacts[wall.ID()] != nil {
					t.Fatal("orphan contacts or private history survived component removal")
				}
			}
			c := contactsOf(t, world, player)
			if len(c.Current) != 0 || len(c.Previous) != 1 {
				t.Fatalf("want exit, got %v", c)
			}
			tick(t, world, sys.Update)
			c = contactsOf(t, world, player)
			if len(c.Current) != 0 || len(c.Previous) != 0 {
				t.Fatalf("want cleared exit, got %v", c)
			}
			switch action {
			case "inactive":
				err = wall.SetComponent(world, collider)
			case "collider removed":
				err = wall.AddComponent(world, collider)
			case "transform removed":
				err = wall.AddComponent(world, transform)
			case "destroyed":
				wall, err = world.NewEntity(transform, collider)
			}
			if err != nil {
				t.Fatal(err)
			}
			tick(t, world, sys.Update)
			for _, entity := range []core.Entity{player, wall} {
				c = contactsOf(t, world, entity)
				if len(c.Current) != 1 || len(c.Previous) != 0 {
					t.Fatalf("want fresh enter, got %v", c)
				}
			}
			tick(t, world, sys.Update)
			for _, entity := range []core.Entity{player, wall} {
				c = contactsOf(t, world, entity)
				if len(c.Current) != 1 || !slices.Equal(c.Current, c.Previous) {
					t.Fatalf("want stay after reactivation, got %v", c)
				}
			}
		})
	}
}

func TestSystem_StaticFiltersCanCreateAndChangeContacts(t *testing.T) {
	world := newCollisionWorld(t)
	sys := NewSystem()
	player, wall := playerAndWall(t, world)
	collider, _ := player.Component[Collider](world)
	collider.Mask = 0
	if err := player.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	collider.Mask = 1
	if err := player.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	if c := contactsOf(t, world, player); len(c.Current) != 1 || len(c.Previous) != 0 {
		t.Fatalf("mask change should create an enter: %v", c)
	}
	collider.Trigger = true
	if err := player.SetComponent(world, collider); err != nil {
		t.Fatal(err)
	}
	tick(t, world, sys)
	for _, entity := range []core.Entity{player, wall} {
		c := contactsOf(t, world, entity)
		if !c.Current[0].Trigger || c.Previous[0].Trigger {
			t.Fatalf("trigger change overwrote history: %v", c)
		}
	}
}
