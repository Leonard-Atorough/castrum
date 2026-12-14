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
	if err := child.AddComponent(w, Parent{Entity: parent}); err != nil {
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
					if err := e.AddComponent(w, Parent{Entity: parent}); err != nil {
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
	if err := mid.AddComponent(w, Parent{Entity: parent}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	leaf := mustQueryEntity(t, w, Transform{Position: geom.Vector2{X: 0, Y: 2}})
	if err := leaf.AddComponent(w, Parent{Entity: mid}); err != nil {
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
	if err := child.AddComponent(w, Parent{Entity: parent}); err != nil {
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
	t.Skip("pending reconcile API")
}

func TestHierarchyAttachRejectsCycle(t *testing.T) {
	t.Skip("pending reconcile API")
}

func TestDestroyParentCascadesToChildren(t *testing.T) {
	t.Skip("pending cascade wiring in World.DestroyEntity")
}

func TestDestroyParentOrphansNoCascadeChild(t *testing.T) {
	t.Skip("pending cascade wiring in World.DestroyEntity")
}
