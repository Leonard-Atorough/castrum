package core

import (
	"math"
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

func TestTransformPropagationComposesParentAndChild(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	child := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 0}})
	if err := child.TryAddComponent(w, Parent{Entity: parent}); err != nil {
		t.Fatalf("attach parent: %v", err)
	}

	runPropagation(t, w)

	if got := worldPosition(t, child, w); got != (geom.Vector2{X: 11, Y: 0}) {
		t.Fatalf("child world position = %v, want (11, 0)", got)
	}
}

func TestTransformPropagationChain(t *testing.T) {
	for _, tc := range []struct {
		name       string
		transforms []Transform // root first, leaf last
		want       geom.Vector2
	}{
		{
			name: "three levels translate",
			transforms: []Transform{
				{Position: geom.Vector2{X: 10, Y: 0}},
				{Position: geom.Vector2{X: 1, Y: 0}},
				{Position: geom.Vector2{X: 0, Y: 2}},
			},
			want: geom.Vector2{X: 11, Y: 2},
		},
		{
			name: "parent rotation applies to child offset",
			transforms: []Transform{
				{Position: geom.Vector2{}, Rotation: math.Pi / 2},
				{Position: geom.Vector2{X: 1, Y: 0}},
			},
			want: geom.Vector2{X: 0, Y: 1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorld()
			var parent Entity
			var leaf Entity
			for i, tr := range tc.transforms {
				e := mustQueryEntity(t, w, tr)
				if i > 0 {
					if err := e.TryAddComponent(w, Parent{Entity: parent}); err != nil {
						t.Fatalf("attach parent: %v", err)
					}
				}
				parent, leaf = e, e
			}

			runPropagation(t, w)

			got := worldPosition(t, leaf, w)
			if math.Abs(got.X-tc.want.X) > 1e-9 || math.Abs(got.Y-tc.want.Y) > 1e-9 {
				t.Fatalf("leaf world position = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTransformPropagationSkipsTransformlessAncestor(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	mid := mustQueryEntity(t, w) // logic-only node: no Transform
	if err := mid.TryAddComponent(w, Parent{Entity: parent}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	leaf := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 0, Y: 2}})
	if err := leaf.TryAddComponent(w, Parent{Entity: mid}); err != nil {
		t.Fatalf("attach: %v", err)
	}

	runPropagation(t, w) // must not error; mid is passed through as identity

	if got := worldPosition(t, leaf, w); got != (geom.Vector2{X: 10, Y: 2}) {
		t.Fatalf("leaf world position = %v, want (10, 2)", got)
	}
}

func TestTransformPropagationDoesNotRestampUnchanged(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	child := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 0}})
	if err := child.TryAddComponent(w, Parent{Entity: parent}); err != nil {
		t.Fatalf("attach parent: %v", err)
	}

	w.AdvanceTick()
	runPropagation(t, w)
	_, stamped, _ := child.ChangedOn[WorldTransform](w)
	w.AdvanceTick()
	runPropagation(t, w)
	if _, again, _ := child.ChangedOn[WorldTransform](w); again != stamped {
		t.Fatalf("unchanged child restamped: changed tick %d -> %d", stamped, again)
	}
}

func TestHierarchyAttachMaintainsChildren(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{})
	child := mustQueryEntity(t, w, Transform{})

	var cmds Commands
	cmds.Attach(child, parent, false)
	if err := cmds.Flush(w); err != nil {
		t.Fatalf("flush: %v", err)
	}

	children, ok := parent.Component[Children](w)
	if !ok || len(children.Entities) != 1 || children.Entities[0] != child {
		t.Fatalf("parent Children = %v, %v; want [%d]", children.Entities, ok, child.ID())
	}
	if p, ok := child.Component[Parent](w); !ok || p.Entity != parent {
		t.Fatalf("child Parent = %v, %v; want %d", p.Entity, ok, parent.ID())
	}
}

func TestHierarchyAttachRejectsCycle(t *testing.T) {
	w := NewWorld()
	a := mustQueryEntity(t, w, Transform{})
	b := mustQueryEntity(t, w, Transform{})

	var cmds Commands
	cmds.Attach(b, a, false)
	if err := cmds.Flush(w); err != nil {
		t.Fatalf("flush attach: %v", err)
	}
	cmds.Attach(a, b, false) // would create a cycle
	if err := cmds.Flush(w); err == nil {
		t.Fatal("flush of cyclic attach should error")
	}
}

func TestDestroyParentCascadesToChildren(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{})
	child := mustQueryEntity(t, w, Transform{})

	var cmds Commands
	cmds.Attach(child, parent, false)
	if err := cmds.Flush(w); err != nil {
		t.Fatal(err)
	}
	if err := parent.TryUpdate(w, func(c *Children) { c.cascade = true }); err != nil {
		t.Fatal(err)
	}
	cmds.DestroyTree(parent)
	if err := cmds.Flush(w); err != nil {
		t.Fatalf("flush destroy: %v", err)
	}
	if w.HasEntity(parent) || w.HasEntity(child) {
		t.Fatalf("cascade destroy left entities: parent=%v child=%v", w.HasEntity(parent), w.HasEntity(child))
	}
}

func TestDestroyParentOrphansNoCascadeChild(t *testing.T) {
	w := NewWorld()
	parent := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 10, Y: 0}})
	child := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 1, Y: 0}})

	var cmds Commands
	cmds.Attach(child, parent, true) // noCascade: orphan instead of destroy
	if err := cmds.Flush(w); err != nil {
		t.Fatal(err)
	}
	runPropagation(t, w) // child world transform is now (11, 0)

	cmds.DestroyTree(parent)
	if err := cmds.Flush(w); err != nil {
		t.Fatalf("flush destroy: %v", err)
	}
	if w.HasEntity(parent) {
		t.Fatal("parent should be destroyed")
	}
	if !w.HasEntity(child) {
		t.Fatal("noCascade child should survive")
	}
	if child.HasComponent[Parent](w) {
		t.Fatal("orphaned child should have no Parent")
	}
	tr, _ := child.Component[Transform](w)
	if tr.Position != (geom.Vector2{X: 11, Y: 0}) {
		t.Fatalf("orphaned child local position = %v, want baked world (11, 0)", tr.Position)
	}
}
