package core

import (
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
)

func TestWorldTransformValidation(t *testing.T) {
	for _, rotation := range []float64{0.1, 0.37, math.Pi / 4, 2.3} {
		transform := Transform{
			Position: geom.Vector2{X: 5, Y: -3},
			Rotation: rotation,
			Scale:    geom.Vector2{X: 2, Y: 3},
		}
		NewWorld().NewEntity(transform)
	}

	tinyScale := Transform{Scale: geom.Vector2{X: 1e-200, Y: 1e-200}}
	NewWorld().NewEntity(tinyScale)

	singular := WorldTransform(geom.Transformation2D{
		A: geom.Vector2{X: 1},
		B: geom.Vector2{X: 2},
	})
	if err := singular.Validate(); err == nil {
		t.Error("Validate() accepted a singular matrix")
	}

	rounding := WorldTransform(geom.Transformation2D{
		A: geom.Vector2{X: 1e6},
		B: geom.Vector2{X: 1e-7, Y: 1e6},
	})
	if err := rounding.Validate(); err != nil {
		t.Errorf("Validate() rejected near-orthogonal axes: %v", err)
	}
}

func runCapture(t *testing.T, capture SystemFunc, w *World) {
	t.Helper()
	if err := capture(&Context{World: w}); err != nil {
		t.Fatalf("capture: %v", err)
	}
}

// depTag is a component that is not a Transform, for pairing tests that
// need a spawned entity without Transform state.
type depTag struct{}

func TestPrevCaptureSnapshotsTickStartState(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity(Transform{
		Position: geom.Vector2{X: 10, Y: 0},
		Rotation: 0.25,
		Scale:    geom.Vector2{X: 2, Y: 2},
	})
	capture := UpdatePrevTransformSystem()

	runCapture(t, capture, w)

	entity.SetComponent(w, Transform{
		Position: geom.Vector2{X: 20, Y: 0},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 4, Y: 0},
	})
	runCapture(t, NewTransformPropagationSystem(), w)
	runCapture(t, capture, w)

	prev, ok := entity.Component[PrevTransform](w)
	if !ok {
		t.Fatal("entity missing PrevTransform after capture")
	}
	prevPos, prevRot, prevScale := geom.Transformation2D(prev).FromMatrix()
	if prevPos.X != 20 {
		t.Fatalf("prev position = %v, want 20 (the tick-start state)", prevPos)
	}
	if prevRot != 0.5 {
		t.Fatalf("prev rotation = %v, want 0.5 (the tick-start state)", prevRot)
	}
	if prevScale != (geom.Vector2{X: 4, Y: 1}) {
		t.Fatalf("prev scale = %v, want (4, 1): the tick-start state with the zero axis normalized", prevScale)
	}

	// The next gameplay move advances curr past prev: the render pair.
	entity.SetComponent(w, Transform{
		Position: geom.Vector2{X: 30, Y: 0},
		Rotation: 0.75,
		Scale:    geom.Vector2{X: 6, Y: 6},
	})
	runCapture(t, NewTransformPropagationSystem(), w)
	curr, _ := entity.Component[Transform](w)
	prev, _ = entity.Component[PrevTransform](w)
	prevPos, prevRot, prevScale = geom.Transformation2D(prev).FromMatrix()
	if prevPos.X != 20 || curr.Position.X != 30 {
		t.Fatalf("render pair = (%v, %v), want (20, 30)", prevPos, curr.Position)
	}
	if prevRot != 0.5 || curr.Rotation != 0.75 {
		t.Fatalf("render rotation pair = (%v, %v), want (0.5, 0.75)", prevRot, curr.Rotation)
	}
	if prevScale != (geom.Vector2{X: 4, Y: 1}) || curr.Scale != (geom.Vector2{X: 6, Y: 6}) {
		t.Fatalf("render scale pair = (%v, %v), want ((4, 1), (6, 6))", prevScale, curr.Scale)
	}
}

func TestAddComponentTransformCompletesPair(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity(depTag{})

	pos := geom.Vector2{X: 7, Y: 9}
	attach := Transform{Position: pos, Rotation: 0.25, Scale: geom.Vector2{X: 2, Y: 3}}
	entity.AddComponent(w, attach)
	prev, ok := entity.Component[PrevTransform](w)
	if !ok {
		t.Fatal("AddComponent(Transform) must attach the pair's PrevTransform")
	}
	prevPos, prevRot, prevScale := geom.Transformation2D(prev).FromMatrix()
	if prevPos != pos {
		t.Fatalf("prev = %v, want the attach position %v", prevPos, pos)
	}
	if prevRot != 0.25 || prevScale != (geom.Vector2{X: 2, Y: 3}) {
		t.Fatalf("prev rotation/scale = %v/%v, want the attach state 0.25/(2, 3)", prevRot, prevScale)
	}

	runCapture(t, UpdatePrevTransformSystem(), w)
	entity.SetComponent(w, Transform{Position: geom.Vector2{X: 20, Y: 0}, Scale: geom.Vector2{X: 1, Y: 1}})
	runCapture(t, NewTransformPropagationSystem(), w)
	runCapture(t, UpdatePrevTransformSystem(), w)
	prev, _ = entity.Component[PrevTransform](w)
	prevPos, _, _ = geom.Transformation2D(prev).FromMatrix()
	if prevPos.X != 20 {
		t.Fatalf("prev after second capture = %v, want the tick-start position", prevPos)
	}
}

func TestAddComponentTransformKeepsExistingPrev(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity(PrevTransform(geom.NewTransformation2D(geom.Vector2{X: 1, Y: 2}, 0, geom.Vector2{X: 1, Y: 1})))
	entity.AddComponent(w, Transform{Position: geom.Vector2{X: 8, Y: 8}, Scale: geom.Vector2{X: 1, Y: 1}})
	prev, _ := entity.Component[PrevTransform](w)
	prevPos, _, _ := geom.Transformation2D(prev).FromMatrix()
	if prevPos.X != 1 || prevPos.Y != 2 {
		t.Fatalf("prev = %v, want the explicit (1, 2) preserved", prevPos)
	}
}

func TestPrevCaptureSkipsEntitiesWithoutTransform(t *testing.T) {
	w := NewWorld()
	w.NewEntity(depTag{})
	capture := UpdatePrevTransformSystem()
	runCapture(t, capture, w) // must not error or add PrevTransform to it
}

func TestWorldTransformValidateAllowsShear(t *testing.T) {
	sheared := WorldTransform(geom.Transformation2D{
		A: geom.Vector2{X: 1},
		B: geom.Vector2{X: 0.2, Y: 1},
	})
	if err := sheared.Validate(); err != nil {
		t.Fatalf("Validate rejected shear: %v", err)
	}
	singular := WorldTransform(geom.Transformation2D{A: geom.Vector2{X: 1}, B: geom.Vector2{X: 2}})
	if err := singular.Validate(); err == nil {
		t.Fatal("Validate accepted a singular matrix")
	}
}
