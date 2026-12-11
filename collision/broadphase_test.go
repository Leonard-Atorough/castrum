package collision

import (
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

func TestBroadphaseSyncIsTransactional(t *testing.T) {
	h := newCollisionHarness(t)
	collider, err := NewCircleCollider(geom.Circle{Radius: 1})
	if err != nil {
		t.Fatal(err)
	}
	target, err := h.world.NewEntity(core.Transform{Position: geom.Vector2{X: 1000}}, collider)
	if err != nil {
		t.Fatal(err)
	}
	invalid, err := h.world.NewEntity(core.Transform{Position: geom.Vector2{X: math.MaxFloat64}}, collider)
	if err != nil {
		t.Fatal(err)
	}
	queries, err := h.world.Resource[*Queries]()
	if err != nil {
		t.Fatal(err)
	}

	if hit, ok := queries.Raycast(pointSegment(geom.Vector2{X: 1000}), RaycastFilter{Mask: math.MaxUint32}); ok {
		t.Fatalf("raycast before first sync hit entity %d", hit.Entity)
	}
	if err := h.step(nil); err == nil {
		t.Fatal("sync with an unindexable transform should fail")
	}
	if queries.Tick() != 0 {
		t.Fatalf("failed initial sync published tick %d", queries.Tick())
	}

	tick(t, h, func() {
		if err := invalid.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: 2000}}); err != nil {
			t.Fatal(err)
		}
	})
	if got, want := queries.Tick(), h.ctx.Tick; got != want {
		t.Fatalf("published tick = %d, want %d", got, want)
	}
	if hit, ok := queries.Raycast(pointSegment(geom.Vector2{X: 1000}), RaycastFilter{Mask: math.MaxUint32}); !ok || hit.Entity != target {
		t.Fatalf("initial raycast = %+v, %t; want target %d", hit, ok, target.ID())
	}

	publishedTick := queries.Tick()
	if err := h.step(func() {
		if err := target.SetComponent(h.world, core.Transform{}); err != nil {
			t.Fatal(err)
		}
		if err := invalid.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: math.MaxFloat64}}); err != nil {
			t.Fatal(err)
		}
	}); err == nil {
		t.Fatal("sync with a non-finite transform should fail")
	}

	if got := queries.Tick(); got != publishedTick {
		t.Fatalf("failed sync published tick %d, want previous tick %d", got, publishedTick)
	}
	if hit, ok := queries.Raycast(pointSegment(geom.Vector2{X: 1000}), RaycastFilter{Mask: math.MaxUint32}); !ok || hit.Entity != target {
		t.Fatalf("raycast after failed sync = %+v, %t; want previous target %d", hit, ok, target.ID())
	}
	if _, ok := queries.Raycast(pointSegment(geom.Vector2{}), RaycastFilter{Mask: math.MaxUint32}); ok {
		t.Fatal("failed sync exposed staged collider state")
	}

	tick(t, h, func() {
		if err := invalid.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: 2000}}); err != nil {
			t.Fatal(err)
		}
	})

	if got, want := queries.Tick(), h.ctx.Tick; got != want {
		t.Fatalf("retried sync published tick %d, want %d", got, want)
	}
	if hit, ok := queries.Raycast(pointSegment(geom.Vector2{}), RaycastFilter{Mask: math.MaxUint32}); !ok || hit.Entity != target {
		t.Fatalf("raycast after successful retry = %+v, %t; want target %d", hit, ok, target.ID())
	}
	if _, ok := queries.Raycast(pointSegment(geom.Vector2{X: 1000}), RaycastFilter{Mask: math.MaxUint32}); ok {
		t.Fatal("successful retry retained target's old bounds")
	}
}

func pointSegment(point geom.Vector2) geom.Segment {
	return geom.Segment{Start: point, End: point}
}

func TestBroadphaseIndexesLargeCollider(t *testing.T) {
	h := newCollisionHarness(t)
	collider, err := NewRectangleCollider(geom.Rect{
		Min: geom.Vector2{X: -5e5, Y: -5e5},
		Max: geom.Vector2{X: 5e5, Y: 5e5},
	})
	if err != nil {
		t.Fatal(err)
	}
	entity, err := h.world.NewEntity(core.Transform{}, collider)
	if err != nil {
		t.Fatal(err)
	}
	h.step(nil)
	queries, err := h.world.Resource[*Queries]()
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range []geom.Segment{
		pointSegment(geom.Vector2{}),
		{Start: geom.Vector2{X: -1e6}, End: geom.Vector2{X: 1e6}},
	} {
		if hit, ok := queries.Raycast(segment, RaycastFilter{Mask: math.MaxUint32}); !ok || hit.Entity != entity {
			t.Fatalf("Raycast(%v) = %+v, %t; want entity %d", segment, hit, ok, entity.ID())
		}
	}
}
