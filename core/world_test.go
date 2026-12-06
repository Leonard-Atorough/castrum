package core

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
)

type depA struct{}

func TestNewEntityAssignsSequentialIDs(t *testing.T) {
	w := NewWorld()
	e1, _ := w.NewEntity(position{})
	e2, _ := w.NewEntity(position{})
	if e1.ID() == e2.ID() {
		t.Errorf("entities got the same ID %d", e1.ID())
	}
	if e2.ID() != e1.ID()+1 {
		t.Errorf("IDs not sequential: %d then %d", e1.ID(), e2.ID())
	}
	for _, e := range []Entity{e1, e2} {
		if !w.HasEntity(e) {
			t.Errorf("entity %d should be alive after creation", e.ID())
		}
	}
}

func TestEntityHandlesReflectWorldLifetime(t *testing.T) {
	w := NewWorld()
	if w.HasEntity(Entity{}) || w.HasEntity(NewEntity(0)) {
		t.Fatal("zero must not identify an entity")
	}
	entity, err := w.NewEntity()
	if err != nil {
		t.Fatal(err)
	}
	if entity.ID() == 0 || !w.HasEntity(entity) {
		t.Fatal("spawned entity must have a nonzero live handle")
	}
	copy := NewEntity(entity.ID())
	if copy != entity || !w.HasEntity(copy) {
		t.Fatal("minted handle must identify the same entity")
	}
	if err := w.DestroyEntity(copy); err != nil {
		t.Fatal(err)
	}
	if w.HasEntity(entity) || w.HasEntity(copy) {
		t.Fatal("all handles must observe destruction")
	}
	next, err := w.NewEntity()
	if err != nil || next == entity {
		t.Fatalf("new entity = %v, %v; want a fresh handle", next, err)
	}
}

func TestEntityIDsDoNotWrap(t *testing.T) {
	w := NewWorld()
	w.nextEntityID = ^EntityID(0)
	if entities, err := w.NewEntities(2); err == nil || entities != nil {
		t.Fatal("batch spanning ID exhaustion must fail")
	}
	last, err := w.NewEntity()
	if err != nil || last.ID() != ^EntityID(0) {
		t.Fatalf("last entity = %v, %v", last, err)
	}
	if entity, err := w.NewEntity(); err == nil || entity != (Entity{}) {
		t.Fatalf("spawn after exhaustion = %v, %v", entity, err)
	}
	if w.HasEntity(Entity{}) || !w.HasEntity(last) {
		t.Fatal("ID exhaustion changed existing entities or created the zero entity")
	}
}

func TestNewEntitiesCreatesBatch(t *testing.T) {
	w := NewWorld()
	first, err := w.NewEntity(position{x: 0})
	if err != nil {
		t.Fatalf("NewEntity: %v", err)
	}
	entities, err := w.NewEntities(3, position{x: 1})
	if err != nil {
		t.Fatalf("NewEntities: %v", err)
	}
	if len(entities) != 3 {
		t.Fatalf("NewEntities(3) returned %d entities, want 3", len(entities))
	}
	seen := map[EntityID]bool{}
	seen[first.ID()] = true
	for _, e := range entities {
		if seen[e.ID()] {
			t.Errorf("duplicate ID %d in batch", e.ID())
		}
		seen[e.ID()] = true
		if !e.HasComponent[position](w) {
			t.Errorf("entity %d missing its components", e.ID())
		}
		component, ok := e.Component[position](w)
		if !ok || component.x != 1 {
			t.Errorf("entity %d position = %+v, ok %t; want x=1", e.ID(), component, ok)
		}
	}
}

func TestNewEntitiesRejectsNonPositiveCount(t *testing.T) {
	w := NewWorld()
	for _, count := range []int{0, -1} {
		entities, err := w.NewEntities(count, position{})
		if err == nil || entities != nil || !strings.Contains(err.Error(), "count must be positive") {
			t.Errorf("NewEntities(%d) = %v, %v; want positive-count error and no entities", count, entities, err)
		}
	}
	entity, err := w.NewEntity(position{})
	if err != nil {
		t.Fatalf("NewEntity after rejected batch: %v", err)
	}
	if entity.ID() != 1 {
		t.Errorf("ID after rejected batch = %d, want 1", entity.ID())
	}
}

func TestNewEntitiesRollsBackIDsOnFailure(t *testing.T) {
	w := NewWorld()
	if _, err := w.NewEntity(position{x: 0}); err != nil {
		t.Fatalf("NewEntity: %v", err)
	}
	w.nextEntityID = 1

	entities, err := w.NewEntities(2, position{x: 1})
	if err == nil || entities != nil {
		t.Fatalf("colliding batch = %v, %v; want an error and no entities", entities, err)
	}
	if w.nextEntityID != 1 {
		t.Fatalf("nextEntityID after failed batch = %d, want 1 (rolled back)", w.nextEntityID)
	}
	if w.HasEntity(NewEntity(2)) {
		t.Fatal("failed batch must not leave entities behind")
	}
}

func TestDestroyEntityRemovesComponents(t *testing.T) {
	w := NewWorld()
	e, _ := w.NewEntity(position{})
	if err := w.DestroyEntity(e); err != nil {
		t.Fatalf("DestroyEntity: %v", err)
	}
	if w.HasEntity(e) {
		t.Error("destroyed entity should not exist")
	}
	if _, ok := e.Component[position](w); ok {
		t.Error("Component on a destroyed entity should report false")
	}
}

func TestDestroyEntityTwiceErrors(t *testing.T) {
	w := NewWorld()
	e, _ := w.NewEntity(position{})
	if err := w.DestroyEntity(e); err != nil {
		t.Fatalf("first DestroyEntity: %v", err)
	}
	if err := w.DestroyEntity(e); err == nil {
		t.Error("destroying an already-destroyed entity should error")
	}
}

func TestDestroyEntitiesAll(t *testing.T) {
	w := NewWorld()
	entities, _ := w.NewEntities(2, position{})
	if err := w.DestroyEntities(entities); err != nil {
		t.Fatalf("DestroyEntities: %v", err)
	}
	for _, e := range entities {
		if w.HasEntity(e) {
			t.Errorf("entity %d should be dead", e.ID())
		}
		if e.HasComponent[position](w) {
			t.Errorf("entity %d components should be gone", e.ID())
		}
	}
}

func TestDestroyEntitiesStopsAtFirstError(t *testing.T) {
	w := NewWorld()
	e1, _ := w.NewEntity(position{})
	e2, _ := w.NewEntity(position{})
	if err := w.DestroyEntity(e1); err != nil {
		t.Fatalf("DestroyEntity: %v", err)
	}
	if err := w.DestroyEntities([]Entity{e1, e2}); err == nil {
		t.Error("DestroyEntities should fail when any entity fails to destroy")
	}
	if !w.HasEntity(e2) {
		t.Error("DestroyEntities should stop at the first failure, leaving later entities untouched")
	}
}

func TestEntityMintedFromIDResolvesComponents(t *testing.T) {
	w := NewWorld()
	e, _ := w.NewEntity(queryPos{X: 1, Y: 2})
	id := e.ID()

	// The flow query results rely on: collect an ID, mint a handle, work.
	e = NewEntity(id)
	pos, ok := e.Component[queryPos](w)
	if !ok || pos.X != 1 {
		t.Fatalf("Component = %v, %v, want the stored value", pos, ok)
	}
	if e.HasComponent[queryVel](w) {
		t.Fatal("HasComponent should be false for a type the entity lacks")
	}

	if err := e.AddComponent(w, queryVel{X: 5, Y: 6}); err != nil {
		t.Fatalf("AddComponent: %v", err)
	}
	if !e.HasComponent[queryVel](w) {
		t.Fatal("HasComponent should be true after AddComponent")
	}

	if err := e.SetComponent(w, queryPos{X: 9, Y: 9}); err != nil {
		t.Fatalf("SetComponent: %v", err)
	}
	if pos, _ := e.Component[queryPos](w); pos.X != 9 {
		t.Fatalf("Component = %v, want the overwritten value", pos)
	}

	if err := e.RemoveComponent[queryVel](w); err != nil {
		t.Fatalf("RemoveComponent: %v", err)
	}
	if e.HasComponent[queryVel](w) {
		t.Fatal("HasComponent should be false after RemoveComponent")
	}

	if err := w.DestroyEntity(e); err != nil {
		t.Fatalf("DestroyEntity: %v", err)
	}
	if w.HasEntity(e) {
		t.Fatal("DestroyEntity should remove the entity")
	}
	if _, ok := e.Component[queryPos](w); ok {
		t.Fatal("Component should report false for a destroyed entity")
	}
}

func TestEntityRemoveComponentPreservesRemainingValues(t *testing.T) {
	w := NewWorld()
	want := queryVel{X: 5, Y: 6}
	e, err := w.NewEntity(queryPos{X: 1, Y: 2}, want)
	if err != nil {
		t.Fatalf("NewEntity: %v", err)
	}

	if err := e.RemoveComponent[queryPos](w); err != nil {
		t.Fatalf("RemoveComponent: %v", err)
	}
	if e.HasComponent[queryPos](w) {
		t.Error("removed component should not be present")
	}
	if _, ok := e.Component[queryPos](w); ok {
		t.Error("removed component should not be readable")
	}
	if got, ok := e.Component[queryVel](w); !ok || got != want {
		t.Errorf("remaining component = %v, %v; want %v, true", got, ok, want)
	}
}

func TestEntitySetComponentMissingErrors(t *testing.T) {
	w := NewWorld()
	e, _ := w.NewEntity(queryPos{X: 1, Y: 1})

	if err := e.SetComponent(w, queryVel{X: 2, Y: 2}); err == nil {
		t.Fatal("SetComponent for a type the entity lacks should error")
	}
	ghost := NewEntity(9999)
	if err := ghost.SetComponent(w, queryPos{}); err == nil {
		t.Fatal("SetComponent for a nonexistent entity should error")
	}
}
func TestNewEntityNilComponentErrors(t *testing.T) {
	w := NewWorld()
	if _, err := w.NewEntity(queryPos{X: 1, Y: 1}, nil); err == nil {
		t.Fatal("NewEntity with a nil component should return an error")
	}

	// A failed spawn must consume no ID and leave no state behind.
	e, err := w.NewEntity(queryPos{X: 2, Y: 2})
	if err != nil {
		t.Fatalf("NewEntity after a failed spawn: %v", err)
	}
	if e.ID() != 1 {
		t.Fatalf("successful spawn after a failed one got ID %d, want 1 (failed spawn burned no ID)", e.ID())
	}

	// NewEntities propagates the error without partial results.
	if entities, err := w.NewEntities(2, queryPos{X: 3, Y: 3}, nil); err == nil || entities != nil {
		t.Fatal("NewEntities with a nil component should return an error and no entities")
	}
}

func TestWorldCreationRejectsPointerComponents(t *testing.T) {
	var nilPointer *queryPos
	for _, component := range []*queryPos{{X: 1}, nilPointer} {
		t.Run(fmt.Sprintf("%v", component), func(t *testing.T) {
			w := NewWorld()
			if _, err := w.NewEntity(component); err == nil || !strings.Contains(err.Error(), "pointer") {
				t.Fatalf("NewEntity error = %v, want pointer error", err)
			}
			if entities, err := w.NewEntities(2, component); err == nil || !strings.Contains(err.Error(), "pointer") || entities != nil {
				t.Fatalf("NewEntities = %v, %v; want pointer error and no entities", entities, err)
			}
			entity, err := w.NewEntity(queryPos{X: 2})
			if err != nil || entity.ID() != 1 {
				t.Fatalf("value component after failures = %v, %v; want ID 1", entity, err)
			}
		})
	}
}

func TestNewEntityDoesNotWriteCallerBackingArray(t *testing.T) {
	w := NewWorld()
	comps := make([]any, 1, 4)
	comps[0] = Transform{Position: geom.Vector2{X: 3, Y: 4}}

	entity, err := w.NewEntity(comps...)
	if err != nil {
		t.Fatalf("NewEntity: %v", err)
	}
	if len(comps) != 1 {
		t.Fatalf("caller slice grew to len %d", len(comps))
	}
	backing := comps[:cap(comps)]
	for i := 1; i < len(backing); i++ {
		if backing[i] != nil {
			t.Fatalf("caller backing array[%d] = %v, want nil (append must not write into it)", i, backing[i])
		}
	}
	if !entity.HasComponent[PrevTransform](w) {
		t.Fatal("entity should still get its auto PrevTransform")
	}
}

func TestNewEntityAutoPrevTransform(t *testing.T) {
	w := NewWorld()

	auto, err := w.NewEntity(Transform{
		Position: geom.Vector2{X: 10, Y: 20},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 2, Y: 3},
	})
	if err != nil {
		t.Fatalf("spawn bare Transform: %v", err)
	}
	prev, ok := auto.Component[PrevTransform](w)
	if !ok || prev.Position != (geom.Vector2{X: 10, Y: 20}) {
		t.Errorf("auto prev = %v, ok %v, want the spawn position (10, 20)", prev, ok)
	}
	if !ok || prev.Rotation != 0.5 || prev.Scale != (geom.Vector2{X: 2, Y: 3}) {
		t.Errorf("auto prev rotation/scale = %v/%v, want the spawn state 0.5/(2, 3)", prev.Rotation, prev.Scale)
	}

	// A zero scale axis is the unscaled zero value: the snapshot
	// normalizes it, or interpolation would lerp from 0 at spawn.
	zeroScale, err := w.NewEntity(Transform{Position: geom.Vector2{X: 1, Y: 1}})
	if err != nil {
		t.Fatalf("spawn zero-scale Transform: %v", err)
	}
	prev, ok = zeroScale.Component[PrevTransform](w)
	if !ok || prev.Scale != (geom.Vector2{X: 1, Y: 1}) {
		t.Errorf("zero-scale prev = %v, ok %v, want the zero axis snapshotted as 1", prev, ok)
	}

	explicit, err := w.NewEntity(
		Transform{Position: geom.Vector2{X: 5, Y: 5}, Scale: geom.Vector2{X: 1, Y: 1}},
		PrevTransform{Position: geom.Vector2{X: 1, Y: 2}},
	)
	if err != nil {
		t.Fatalf("spawn explicit prev: %v", err)
	}
	prev, ok = explicit.Component[PrevTransform](w)
	if !ok || prev.Position != (geom.Vector2{X: 1, Y: 2}) {
		t.Errorf("explicit prev = %v, ok %v, want it untouched at (1, 2)", prev, ok)
	}

	bare, err := w.NewEntity(depA{})
	if err != nil {
		t.Fatalf("spawn without Transform: %v", err)
	}
	if bare.HasComponent[PrevTransform](w) {
		t.Error("a spawn without a Transform should not gain a PrevTransform")
	}

	entities, err := w.NewEntities(3, Transform{
		Position: geom.Vector2{X: 7, Y: 8},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 2, Y: 3},
	})
	if err != nil {
		t.Fatalf("spawn batch: %v", err)
	}
	for i, e := range entities {
		prev, ok := e.Component[PrevTransform](w)
		if !ok || prev.Position != (geom.Vector2{X: 7, Y: 8}) {
			t.Errorf("batch entity %d prev = %v, ok %v, want (7, 8)", i, prev, ok)
		}
		if !ok || prev.Rotation != 0.5 || prev.Scale != (geom.Vector2{X: 2, Y: 3}) {
			t.Errorf("batch entity %d prev rotation/scale = %v/%v, want 0.5/(2, 3)", i, prev.Rotation, prev.Scale)
		}
	}
}
