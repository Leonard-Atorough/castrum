package collision

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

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
	playerCollider, err := NewCircleCollider(geom.Circle{Radius: 2})
	if err != nil {
		t.Fatal(err)
	}
	wallCollider, err := NewRectangleCollider(geom.Rect{Min: geom.Vector2{X: 1, Y: -2}, Max: geom.Vector2{X: 3, Y: 2}})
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

func TestSystem_ContactLifecycle(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)
	tick(t, h, nil)
	playerContacts := contactsOf(t, h.world, player)
	wallContacts := contactsOf(t, h.world, wall)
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

	tick(t, h, nil)
	playerContacts = contactsOf(t, h.world, player)
	if len(playerContacts.Current) != 1 || len(playerContacts.Previous) != 1 {
		t.Fatalf("tick 2 player contacts = %v / %v, want stay", playerContacts.Current, playerContacts.Previous)
	}
	if !slices.Equal(playerContacts.Current, playerContacts.Previous) {
		t.Errorf("stay contact changed across an unchanged tick: %v vs %v", playerContacts.Current, playerContacts.Previous)
	}

	tick(t, h, func() {
		if err := player.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: 10, Y: 0}}); err != nil {
			t.Fatal(err)
		}
	})
	playerContacts = contactsOf(t, h.world, player)
	wallContacts = contactsOf(t, h.world, wall)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Fatalf("tick 3 player contacts = %v / %v, want exit", playerContacts.Current, playerContacts.Previous)
	}
	if len(wallContacts.Current) != 0 || len(wallContacts.Previous) != 1 {
		t.Fatalf("tick 3 wall contacts = %v / %v, want exit", wallContacts.Current, wallContacts.Previous)
	}

	tick(t, h, nil)
	playerContacts = contactsOf(t, h.world, player)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 0 {
		t.Fatalf("tick 4 player contacts = %v / %v, want empty", playerContacts.Current, playerContacts.Previous)
	}
}

func TestSystem_AttachesContactsToColliders(t *testing.T) {
	for _, active := range []bool{true, false} {
		t.Run(fmt.Sprint(active), func(t *testing.T) {
			h := newCollisionHarness(t)

			player, _ := playerAndWall(t, h.world)

			if player.HasComponent[Contacts](h.world) {
				t.Fatal("test setup: entity should not have Contacts before the first tick")
			}
			tick(t, h, func() {
				if err := player.Update(h.world, func(c *Collider) { c.Active = active }); err != nil {
					t.Fatal(err)
				}
			})
			if !player.HasComponent[Contacts](h.world) {
				t.Fatal("collision system should attach Contacts even to inactive colliders with transforms")
			}
		})
	}
}

func TestSystem_LayerMaskFiltering(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)

	// One-sided masks do not collide: the wall sits on layer 1 and
	// listens only to layer 1, while the player lives on layer 0.
	collider, _ := wall.Component[Collider](h.world)
	collider.Layers = 1 << 1
	collider.Mask = 1 << 1
	if err := wall.SetComponent(h.world, collider); err != nil {
		t.Fatal(err)
	}

	tick(t, h, nil)
	playerContacts := contactsOf(t, h.world, player)
	wallContacts := contactsOf(t, h.world, wall)
	if len(playerContacts.Current) != 0 {
		t.Errorf("layer 0 player should not contact a wall deaf to layer 0, got %v", playerContacts.Current)
	}
	if len(wallContacts.Current) != 0 {
		t.Errorf("wall deaf to layer 0 should have no contacts, got %v", wallContacts.Current)
	}
}

func TestSystem_TriggerFlagInContacts(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)

	collider, _ := player.Component[Collider](h.world)
	collider.Trigger = true
	if err := player.SetComponent(h.world, collider); err != nil {
		t.Fatal(err)
	}

	tick(t, h, nil)
	playerContacts := contactsOf(t, h.world, player)
	wallContacts := contactsOf(t, h.world, wall)
	if len(playerContacts.Current) != 1 || !playerContacts.Current[0].Trigger {
		t.Fatalf("trigger pair should record a trigger contact, got %v", playerContacts.Current)
	}
	if len(wallContacts.Current) != 1 || !wallContacts.Current[0].Trigger {
		t.Fatalf("the trigger flag mirrors to the partner, got %v", wallContacts.Current)
	}
}

func TestSystem_InactiveColliderStopsColliding(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)

	tick(t, h, nil)
	if len(contactsOf(t, h.world, player).Current) != 1 {
		t.Fatal("test setup: pair should be colliding")
	}

	tick(t, h, func() {
		collider, _ := player.Component[Collider](h.world)
		collider.Active = false
		if err := player.SetComponent(h.world, collider); err != nil {
			t.Fatal(err)
		}
	})
	playerContacts := contactsOf(t, h.world, player)
	wallContacts := contactsOf(t, h.world, wall)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Fatalf("inactive player contacts = %v / %v, want exit", playerContacts.Current, playerContacts.Previous)
	}
	if len(wallContacts.Current) != 0 || len(wallContacts.Previous) != 1 {
		t.Fatalf("wall contacts = %v / %v, want exit", wallContacts.Current, wallContacts.Previous)
	}
}

// The enter arrives through the dirty-proxy path of the spatial index.
func TestSystem_MovingColliderEntersNewPair(t *testing.T) {
	h := newCollisionHarness(t)

	playerCollider, err := NewCircleCollider(geom.Circle{Radius: 2})
	if err != nil {
		t.Fatal(err)
	}
	wallCollider, err := NewRectangleCollider(geom.Rect{Min: geom.Vector2{X: 1, Y: -2}, Max: geom.Vector2{X: 3, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	player, err := h.world.NewEntity(core.Transform{Position: geom.Vector2{X: 50, Y: 0}}, playerCollider)
	if err != nil {
		t.Fatal(err)
	}
	wall, err := h.world.NewEntity(core.Transform{}, wallCollider)
	if err != nil {
		t.Fatal(err)
	}

	tick(t, h, nil)
	if got := contactsOf(t, h.world, player).Current; len(got) != 0 {
		t.Fatalf("separated pair should not contact, got %v", got)
	}

	tick(t, h, func() {
		if err := player.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: 0, Y: 0}}); err != nil {
			t.Fatal(err)
		}
	})
	playerContacts := contactsOf(t, h.world, player)
	if len(playerContacts.Current) != 1 || len(playerContacts.Previous) != 0 {
		t.Fatalf("moved-in player contacts = %v / %v, want enter", playerContacts.Current, playerContacts.Previous)
	}
	if playerContacts.Current[0].Other != wall {
		t.Errorf("contact other = %d, want wall %d", playerContacts.Current[0].Other, wall.ID())
	}
}

func TestSystem_ContactsSortedByOther(t *testing.T) {
	h := newCollisionHarness(t)

	playerCollider, err := NewCircleCollider(geom.Circle{Radius: 10})
	if err != nil {
		t.Fatal(err)
	}
	player, err := h.world.NewEntity(core.Transform{}, playerCollider)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		wallCollider, err := NewCircleCollider(geom.Circle{Radius: 2})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.world.NewEntity(
			core.Transform{Position: geom.Vector2{X: float64(i + 1), Y: 0}},
			wallCollider,
		); err != nil {
			t.Fatal(err)
		}
	}

	tick(t, h, nil)
	playerContacts := contactsOf(t, h.world, player)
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
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)

	tick(t, h, nil)
	if len(contactsOf(t, h.world, player).Current) != 1 {
		t.Fatal("test setup: pair should be colliding")
	}

	tick(t, h, func() {
		if err := wall.RemoveComponent[Collider](h.world); err != nil {
			t.Fatal(err)
		}
	})
	if _, ok := wall.Component[Contacts](h.world); ok {
		t.Error("removed collider should have no Contacts left")
	}
	playerContacts := contactsOf(t, h.world, player)
	if len(playerContacts.Current) != 0 || len(playerContacts.Previous) != 1 {
		t.Errorf("player contacts = %v / %v, want the exit edge", playerContacts.Current, playerContacts.Previous)
	}
}

func TestSystem_GeometryAndFilterChanges(t *testing.T) {
	for _, test := range []struct {
		name          string
		initialOffset geom.Vector2
		change        func(*Collider, *core.Transform) error
		hit           bool
		sameContact   bool
	}{
		{name: "position", change: func(_ *Collider, tr *core.Transform) error { tr.Position.X = 10; return nil }},
		{name: "rotation", initialOffset: geom.Vector2{Y: 2}, change: func(_ *Collider, tr *core.Transform) error {
			tr.Rotation = math.Pi / 2
			return nil
		}},
		{name: "shape", change: func(c *Collider, _ *core.Transform) error {
			return c.SetCircle(geom.Circle{Radius: 0.5})
		}},
		{name: "shape type", change: func(c *Collider, _ *core.Transform) error {
			return c.SetRectangle(geom.Rect{Min: geom.Vector2{X: -0.5, Y: -0.5}, Max: geom.Vector2{X: 0.5, Y: 0.5}})
		}},
		{name: "offset", change: func(c *Collider, _ *core.Transform) error { c.Offset.Y = 10; return nil }},
		{name: "mask", change: func(c *Collider, _ *core.Transform) error { c.Mask = 0; return nil }},
		{name: "layers", change: func(c *Collider, _ *core.Transform) error { c.Layers = 0; return nil }},
		{name: "trigger", hit: true, change: func(c *Collider, _ *core.Transform) error { c.Trigger = true; return nil }},
		{
			name:        "ignored scale and transform offset",
			hit:         true,
			sameContact: true,
			change: func(_ *Collider, tr *core.Transform) error {
				tr.Scale = geom.Vector2{X: 10, Y: 0.1}
				tr.Offset.X = 100
				return nil
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newCollisionHarness(t)
			player, wall := playerAndWall(t, h.world)
			tick(t, h, func() {
				if test.initialOffset != (geom.Vector2{}) {
					if err := player.Update(h.world, func(c *Collider) {
						c.Offset = test.initialOffset
					}); err != nil {
						t.Fatal(err)
					}
				}
			})
			original := contactsOf(t, h.world, player).Current[0]
			tick(t, h, func() {
				collider, _ := player.Component[Collider](h.world)
				transform, _ := player.Component[core.Transform](h.world)
				if err := test.change(&collider, &transform); err != nil {
					t.Fatal(err)
				}
				if err := player.SetComponent(h.world, collider); err != nil {
					t.Fatal(err)
				}
				if err := player.SetComponent(h.world, transform); err != nil {
					t.Fatal(err)
				}
			})
			for _, entity := range []core.Entity{player, wall} {
				c := contactsOf(t, h.world, entity)
				if (len(c.Current) == 1) != test.hit || len(c.Previous) != 1 {
					t.Fatalf("contacts = %v / %v, want hit %v and previous contact", c.Current, c.Previous, test.hit)
				}
			}
			if got := contactsOf(t, h.world, player).Previous[0]; got != original {
				t.Fatalf("previous contact overwritten: got %v, want %v", got, original)
			}
			if test.sameContact && !slices.Equal(
				contactsOf(t, h.world, player).Current,
				[]Contact{original},
			) {
				t.Errorf("ignored transform fields changed contact: got %v, want %v", contactsOf(t, h.world, player).Current, original)
			}
			tick(t, h, nil)
			if !test.hit {
				c := contactsOf(t, h.world, player)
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
			h := newCollisionHarness(t)
			player, wall := playerAndWall(t, h.world)
			if action == "transform removed" {
				tick(t, h, func() {
					if err := wall.RemoveComponent[core.Transform](h.world); err != nil {
						t.Fatal(err)
					}
				})
				if wall.HasComponent[Contacts](h.world) {
					t.Fatal("collider without transform received contact state")
				}
				tick(t, h, func() {
					if err := wall.AddComponent(h.world, core.Transform{}); err != nil {
						t.Fatal(err)
					}
				})
			} else {
				tick(t, h, nil)
			}
			for _, entity := range []core.Entity{player, wall} {
				c := contactsOf(t, h.world, entity)
				if len(c.Current) != 1 || len(c.Previous) != 0 {
					t.Fatalf("want initial enter, got %v", c)
				}
			}
			tick(t, h, nil)
			collider, _ := wall.Component[Collider](h.world)
			transform, _ := wall.Component[core.Transform](h.world)
			tick(t, h, func() {
				var err error
				switch action {
				case "inactive":
					off := collider
					off.Active = false
					err = wall.SetComponent(h.world, off)
				case "collider removed":
					err = wall.RemoveComponent[Collider](h.world)
				case "transform removed":
					err = wall.RemoveComponent[core.Transform](h.world)
				case "destroyed":
					err = h.world.DestroyEntity(wall)
				}
				if err != nil {
					t.Fatal(err)
				}
			})
			if action == "collider removed" || action == "transform removed" {
				if wall.HasComponent[Contacts](h.world) {
					t.Fatal("orphan Contacts component survived component removal")
				}
			}
			c := contactsOf(t, h.world, player)
			if len(c.Current) != 0 || len(c.Previous) != 1 {
				t.Fatalf("want exit, got %v", c)
			}
			tick(t, h, nil)
			c = contactsOf(t, h.world, player)
			if len(c.Current) != 0 || len(c.Previous) != 0 {
				t.Fatalf("want cleared exit, got %v", c)
			}
			tick(t, h, func() {
				var err error
				switch action {
				case "inactive":
					err = wall.SetComponent(h.world, collider)
				case "collider removed":
					err = wall.AddComponent(h.world, collider)
				case "transform removed":
					err = wall.AddComponent(h.world, transform)
				case "destroyed":
					wall, err = h.world.NewEntity(transform, collider)
				}
				if err != nil {
					t.Fatal(err)
				}
			})
			for _, entity := range []core.Entity{player, wall} {
				c = contactsOf(t, h.world, entity)
				if len(c.Current) != 1 || len(c.Previous) != 0 {
					t.Fatalf("want fresh enter, got %v", c)
				}
			}
			tick(t, h, nil)
			for _, entity := range []core.Entity{player, wall} {
				c = contactsOf(t, h.world, entity)
				if len(c.Current) != 1 || !slices.Equal(c.Current, c.Previous) {
					t.Fatalf("want stay after reactivation, got %v", c)
				}
			}
		})
	}
}

func TestSystem_StaticFiltersCanCreateAndChangeContacts(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)
	tick(t, h, func() {
		collider, _ := player.Component[Collider](h.world)
		collider.Mask = 0
		if err := player.SetComponent(h.world, collider); err != nil {
			t.Fatal(err)
		}
	})
	tick(t, h, func() {
		collider, _ := player.Component[Collider](h.world)
		collider.Mask = 1
		if err := player.SetComponent(h.world, collider); err != nil {
			t.Fatal(err)
		}
	})
	if c := contactsOf(t, h.world, player); len(c.Current) != 1 || len(c.Previous) != 0 {
		t.Fatalf("mask change should create an enter: %v", c)
	}
	tick(t, h, func() {
		collider, _ := player.Component[Collider](h.world)
		collider.Trigger = true
		if err := player.SetComponent(h.world, collider); err != nil {
			t.Fatal(err)
		}
	})
	for _, entity := range []core.Entity{player, wall} {
		c := contactsOf(t, h.world, entity)
		if !c.Current[0].Trigger || c.Previous[0].Trigger {
			t.Fatalf("trigger change overwrote history: %v", c)
		}
	}
}
