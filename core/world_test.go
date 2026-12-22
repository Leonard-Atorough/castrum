package core

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
)

type depA struct{}

// mustPanic asserts that fn panics and that the panic message contains the
// call label.
func mustPanic(t *testing.T, call string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Errorf("%s should panic", call)
			return
		}
		msg, ok := r.(string)
		if !ok {
			if f, isFailure := r.(Failure); isFailure {
				msg, ok = f.Error(), true
			}
		}
		if !ok || !strings.Contains(msg, call) {
			t.Errorf("panic = %v, want a message naming %q", r, call)
		}
	}()
	fn()
}

func TestNewEntityAssignsSequentialIDs(t *testing.T) {
	w := NewWorld()
	e1 := w.NewEntity(position{})
	e2 := w.NewEntity(position{})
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
	entity := w.NewEntity()
	if entity.ID() == 0 || !w.HasEntity(entity) {
		t.Fatal("spawned entity must have a nonzero live handle")
	}
	copy := NewEntity(entity.ID())
	if copy != entity || !w.HasEntity(copy) {
		t.Fatal("minted handle must identify the same entity")
	}
	w.DestroyEntity(copy)
	if w.HasEntity(entity) || w.HasEntity(copy) {
		t.Fatal("all handles must observe destruction")
	}
	next := w.NewEntity()
	if next == entity {
		t.Fatalf("new entity = %v; want a fresh handle", next)
	}
}

func TestEntityIDsAreDenseAndUnique(t *testing.T) {
	w := NewWorld()
	e1 := w.NewEntity()
	batch := w.NewEntities(2)
	ids := map[EntityID]bool{e1.ID(): true}
	for _, e := range batch {
		if ids[e.ID()] {
			t.Fatalf("duplicate entity ID %d", e.ID())
		}
		ids[e.ID()] = true
		if !w.HasEntity(e) {
			t.Fatalf("minted entity %d not alive", e.ID())
		}
	}
	if ids[0] {
		t.Fatal("zero entity ID minted")
	}
}

func TestNewEntitiesCreatesBatch(t *testing.T) {
	w := NewWorld()
	first := w.NewEntity(position{x: 0})
	entities := w.NewEntities(3, position{x: 1})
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
		entities, err := Try(func() []Entity { return w.NewEntities(count, position{}) })
		if err == nil || entities != nil || !strings.Contains(err.Error(), "count must be positive") {
			t.Errorf("TryNewEntities(%d) = %v, %v; want positive-count error and no entities", count, entities, err)
		}
		mustPanic(t, "NewEntities", func() { w.NewEntities(count, position{}) })
	}
	entity := w.NewEntity(position{})
	if entity.ID() != 1 {
		t.Errorf("ID after rejected batch = %d, want 1", entity.ID())
	}
}

func TestNewEntitiesFailureLeavesNoEntities(t *testing.T) {
	w := NewWorld()
	w.NewEntity(position{x: 0})

	entities, err := Try(func() []Entity { return w.NewEntities(2, position{x: 1}, nil) })
	if err == nil || entities != nil {
		t.Fatalf("invalid batch = %v, %v; want an error and no entities", entities, err)
	}
	if w.HasEntity(NewEntity(2)) || w.HasEntity(NewEntity(3)) {
		t.Fatal("failed batch must not leave entities behind")
	}
	next := w.NewEntity(position{x: 2})
	if next.ID() != 2 {
		t.Fatalf("ID after failed batch = %d, want 2 (no IDs consumed)", next.ID())
	}
}

func TestDestroyEntityRemovesComponents(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{})
	w.DestroyEntity(e)
	if w.HasEntity(e) {
		t.Error("destroyed entity should not exist")
	}
	if _, ok := e.Component[position](w); ok {
		t.Error("Component on a destroyed entity should report false")
	}
}

func TestDestroyEntityTwice(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{})
	w.DestroyEntity(e)
	if err := TryVoid(func() { w.DestroyEntity(e) }); err == nil {
		t.Error("destroying an already-destroyed entity should error via TryDestroyEntity")
	}
	mustPanic(t, "DestroyEntity", func() { w.DestroyEntity(e) })
}

func TestDestroyEntitiesAll(t *testing.T) {
	w := NewWorld()
	entities := w.NewEntities(2, position{})
	w.DestroyEntities(entities)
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
	e1 := w.NewEntity(position{})
	e2 := w.NewEntity(position{})
	w.DestroyEntity(e1)
	if err := TryVoid(func() { w.DestroyEntities([]Entity{e1, e2}) }); err == nil {
		t.Error("TryDestroyEntities should fail when any entity fails to destroy")
	}
	if !w.HasEntity(e2) {
		t.Error("TryDestroyEntities should stop at the first failure, leaving later entities untouched")
	}
	mustPanic(t, "DestroyEntity", func() { w.DestroyEntities([]Entity{e1, e2}) })
}

func TestEntityMintedFromIDResolvesComponents(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(queryPos{X: 1, Y: 2})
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

	e.AddComponent(w, queryVel{X: 5, Y: 6})
	if !e.HasComponent[queryVel](w) {
		t.Fatal("HasComponent should be true after AddComponent")
	}

	e.SetComponent(w, queryPos{X: 9, Y: 9})
	if pos, _ := e.Component[queryPos](w); pos.X != 9 {
		t.Fatalf("Component = %v, want the overwritten value", pos)
	}

	e.RemoveComponent[queryVel](w)
	if e.HasComponent[queryVel](w) {
		t.Fatal("HasComponent should be false after RemoveComponent")
	}

	w.DestroyEntity(e)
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
	e := w.NewEntity(queryPos{X: 1, Y: 2}, want)

	e.RemoveComponent[queryPos](w)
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

func TestEntitySetComponentMissing(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(queryPos{X: 1, Y: 1})

	if err := TryVoid(func() { e.SetComponent(w, queryVel{X: 2, Y: 2}) }); err == nil {
		t.Fatal("TrySetComponent for a type the entity lacks should error")
	}
	mustPanic(t, "SetComponent", func() { e.SetComponent(w, queryVel{X: 2, Y: 2}) })
	ghost := NewEntity(9999)
	if err := TryVoid(func() { ghost.SetComponent(w, queryPos{}) }); err == nil {
		t.Fatal("TrySetComponent for a nonexistent entity should error")
	}
	mustPanic(t, "SetComponent", func() { ghost.SetComponent(w, queryPos{}) })
}
func TestNewEntityNilComponent(t *testing.T) {
	w := NewWorld()
	if _, err := Try(func() Entity { return w.NewEntity(queryPos{X: 1, Y: 1}, nil) }); err == nil {
		t.Fatal("TryNewEntity with a nil component should return an error")
	}
	mustPanic(t, "NewEntity", func() { w.NewEntity(queryPos{X: 1, Y: 1}, nil) })

	// A failed spawn must consume no ID and leave no state behind.
	e := w.NewEntity(queryPos{X: 2, Y: 2})
	if e.ID() != 1 {
		t.Fatalf("successful spawn after a failed one got ID %d, want 1 (failed spawn burned no ID)", e.ID())
	}

	// NewEntities propagates the error without partial results.
	if entities, err := Try(func() []Entity { return w.NewEntities(2, queryPos{X: 3, Y: 3}, nil) }); err == nil || entities != nil {
		t.Fatal("TryNewEntities with a nil component should return an error and no entities")
	}
}

func TestWorldCreationRejectsPointerComponents(t *testing.T) {
	var nilPointer *queryPos
	for _, component := range []*queryPos{{X: 1}, nilPointer} {
		t.Run(fmt.Sprintf("%v", component), func(t *testing.T) {
			w := NewWorld()
			if _, err := Try(func() Entity { return w.NewEntity(component) }); err == nil || !strings.Contains(err.Error(), "pointer") {
				t.Fatalf("TryNewEntity error = %v, want pointer error", err)
			}
			mustPanic(t, "NewEntity", func() { w.NewEntity(component) })
			if entities, err := Try(func() []Entity { return w.NewEntities(2, component) }); err == nil || !strings.Contains(err.Error(), "pointer") || entities != nil {
				t.Fatalf("TryNewEntities = %v, %v; want pointer error and no entities", entities, err)
			}
			entity := w.NewEntity(queryPos{X: 2})
			if entity.ID() != 1 {
				t.Fatalf("value component after failures = %v; want ID 1", entity)
			}
		})
	}
}

func TestNewEntityDoesNotWriteCallerBackingArray(t *testing.T) {
	w := NewWorld()
	comps := make([]any, 1, 4)
	comps[0] = Transform{Position: geom.Vector2{X: 3, Y: 4}}

	entity := w.NewEntity(comps...)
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

	auto := w.NewEntity(Transform{
		Position: geom.Vector2{X: 10, Y: 20},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 2, Y: 3},
	})
	prev, ok := auto.Component[PrevTransform](w)
	prevPos, prevRot, prevScale := geom.Transformation2D(prev).FromMatrix()
	if !ok || prevPos != (geom.Vector2{X: 10, Y: 20}) {
		t.Errorf("auto prev = %v, ok %v, want the spawn position (10, 20)", prevPos, ok)
	}
	if !ok || prevRot != 0.5 || prevScale != (geom.Vector2{X: 2, Y: 3}) {
		t.Errorf("auto prev rotation/scale = %v/%v, want the spawn state 0.5/(2, 3)", prevRot, prevScale)
	}

	// A zero scale axis is the unscaled zero value: the snapshot
	// normalizes it, or interpolation would lerp from 0 at spawn.
	zeroScale := w.NewEntity(Transform{Position: geom.Vector2{X: 1, Y: 1}})
	prev, ok = zeroScale.Component[PrevTransform](w)
	_, _, prevScale = geom.Transformation2D(prev).FromMatrix()
	if !ok || prevScale != (geom.Vector2{X: 1, Y: 1}) {
		t.Errorf("zero-scale prev scale = %v, ok %v, want the zero axis snapshotted as 1", prevScale, ok)
	}

	explicit := w.NewEntity(
		Transform{Position: geom.Vector2{X: 5, Y: 5}, Scale: geom.Vector2{X: 1, Y: 1}},
		PrevTransform(geom.NewTransformation2D(geom.Vector2{X: 1, Y: 2}, 0, geom.Vector2{X: 1, Y: 1})),
	)
	prev, ok = explicit.Component[PrevTransform](w)
	prevPos, _, _ = geom.Transformation2D(prev).FromMatrix()
	if !ok || prevPos != (geom.Vector2{X: 1, Y: 2}) {
		t.Errorf("explicit prev = %v, ok %v, want it untouched at (1, 2)", prevPos, ok)
	}

	bare := w.NewEntity(depA{})
	if bare.HasComponent[PrevTransform](w) {
		t.Error("a spawn without a Transform should not gain a PrevTransform")
	}

	entities := w.NewEntities(3, Transform{
		Position: geom.Vector2{X: 7, Y: 8},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 2, Y: 3},
	})
	for i, e := range entities {
		prev, ok := e.Component[PrevTransform](w)
		prevPos, prevRot, prevScale := geom.Transformation2D(prev).FromMatrix()
		if !ok || prevPos != (geom.Vector2{X: 7, Y: 8}) {
			t.Errorf("batch entity %d prev = %v, ok %v, want (7, 8)", i, prevPos, ok)
		}
		if !ok || prevRot != 0.5 || prevScale != (geom.Vector2{X: 2, Y: 3}) {
			t.Errorf("batch entity %d prev rotation/scale = %v/%v, want 0.5/(2, 3)", i, prevRot, prevScale)
		}
	}
}
