package core

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
)

func runPropagation(t *testing.T, w *World) {
	t.Helper()
	runCapture(t, NewTransformPropagationSystem(), w)
}

func worldPosition(t *testing.T, e Entity, w *World) geom.Vector2 {
	t.Helper()
	world, ok := e.Component[WorldTransform](w)
	if !ok {
		t.Fatalf("entity %d missing WorldTransform", e.ID())
	}
	return world.MapPoint(geom.Vector2{})
}

func TestAttachSyncsBothSides(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{})
	child := mustQueryEntity(t, w, Transform{})

	child.AddParent(w, parent, false)

	children, ok := parent.Component[Children](w)
	if !ok || len(children.Entities) != 1 || children.Entities[0] != child {
		t.Fatalf("parent Children = %v, %v", children.Entities, ok)
	}
	if p, ok := child.Component[Parent](w); !ok || p.Entity != parent {
		t.Fatalf("child Parent = %v, %v", p.Entity, ok)
	}
}

func TestAttachRejectsCycle(t *testing.T) {
	w := NewWorld()
	a := mustQueryEntity(t, w, Transform{})
	b := mustQueryEntity(t, w, Transform{})
	a.AddParent(w, b, false)
	if err := TryVoid(func() { b.AddParent(w, a, false) }); err == nil {
		t.Fatal("cyclic attach should error")
	}
}

func TestPropagationComposesHierarchy(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	mid := mustQueryEntity(t, w) // no Transform: passes through as identity
	mid.AddParent(w, parent, false)
	child := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 2}})
	child.AddParent(w, mid, false)

	runPropagation(t, w)

	if got := worldPosition(t, child, w); got != (geom.Vector2{X: 11, Y: 2}) {
		t.Fatalf("child world position = %v, want (11, 2)", got)
	}
}

func TestDestroyOrphansChildWithWorldPose(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	child := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 2}})
	child.AddParent(w, parent, false)
	runPropagation(t, w)

	w.DestroyEntity(parent)

	if !w.HasEntity(child) {
		t.Fatal("child should survive parent destruction")
	}
	if child.HasComponent[Parent](w) {
		t.Fatal("orphaned child should have no Parent")
	}
	tr, _ := child.Component[Transform](w)
	if tr.Position != (geom.Vector2{X: 11, Y: 2}) {
		t.Fatalf("orphaned child local position = %v, want baked world (11, 2)", tr.Position)
	}
}

func TestDestroyTreeCascadesUnlessNoCascade(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{})
	cascaded := mustQueryEntity(t, w, Transform{})
	cascaded.AddParent(w, parent, false)
	kept := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 5, Y: 0}})
	kept.AddParent(w, parent, true)

	var cmds Commands
	cmds.DestroyTree(parent)
	if err := cmds.Flush(w); err != nil {
		t.Fatalf("flush: %v", err)
	}

	if w.HasEntity(parent) || w.HasEntity(cascaded) {
		t.Fatal("cascaded entities should be destroyed")
	}
	if !w.HasEntity(kept) || kept.HasComponent[Parent](w) {
		t.Fatal("NoCascade child should survive orphaned")
	}
	if tr, _ := kept.Component[Transform](w); tr.Position != (geom.Vector2{X: 5, Y: 0}) {
		t.Fatalf("orphaned child local = %v, want (5, 0)", tr.Position)
	}
}

func TestOrphanTransformlessNodeKeepsSubtreeWorldPose(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	mid := mustQueryEntity(t, w) // transformless intermediate
	mid.AddParent(w, parent, false)
	leaf := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 2}})
	leaf.AddParent(w, mid, false)
	runPropagation(t, w)

	w.DestroyEntity(parent)

	tr, ok := mid.Component[Transform](w)
	if !ok || tr.Position != (geom.Vector2{X: 10, Y: 0}) {
		t.Fatalf("orphaned transformless mid Transform = %v, %v; want baked (10, 0)", tr.Position, ok)
	}
	prev, _ := mid.Component[PrevTransform](w)
	if pos, _, _ := geom.Transformation2D(prev).FromMatrix(); pos != (geom.Vector2{X: 10, Y: 0}) {
		t.Fatalf("orphaned mid PrevTransform position = %v, want baked (10, 0) so no sweep", pos)
	}
	runPropagation(t, w)
	if got := worldPosition(t, leaf, w); got != (geom.Vector2{X: 11, Y: 2}) {
		t.Fatalf("leaf world position = %v, want (11, 2)", got)
	}
}
