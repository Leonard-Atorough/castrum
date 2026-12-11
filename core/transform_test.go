package core

import (
	"math"
	"strings"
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
		if _, err := NewWorld().NewEntity(transform); err != nil {
			t.Errorf("NewEntity with rotation %v: %v", rotation, err)
		}
	}

	tinyScale := Transform{Scale: geom.Vector2{X: 1e-200, Y: 1e-200}}
	if _, err := NewWorld().NewEntity(tinyScale); err != nil {
		t.Errorf("NewEntity with nonzero tiny scale: %v", err)
	}

	sheared := WorldTransform(geom.Transformation2D{
		A: geom.Vector2{X: 1},
		B: geom.Vector2{X: 0.2, Y: 1},
	})
	if err := sheared.Validate(); err == nil || !strings.Contains(err.Error(), "shear") {
		t.Errorf("Validate() error = %v, want clear shear error", err)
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
	entity, err := w.NewEntity(Transform{
		Position: geom.Vector2{X: 10, Y: 0},
		Rotation: 0.25,
		Scale:    geom.Vector2{X: 2, Y: 2},
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	capture := UpdatePrevTransformSystem()

	runCapture(t, capture, w)

	if err := entity.SetComponent(w, Transform{
		Position: geom.Vector2{X: 20, Y: 0},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 4, Y: 0},
	}); err != nil {
		t.Fatalf("move: %v", err)
	}
	runCapture(t, UpdateGlobalTransformSystem(), w)
	runCapture(t, capture, w)

	prev, ok := entity.Component[PrevTransform](w)
	if !ok {
		t.Fatal("entity missing PrevTransform after capture")
	}
	if prev.Position.X != 20 {
		t.Fatalf("prev position = %v, want 20 (the tick-start state)", prev.Position)
	}
	if prev.Rotation != 0.5 {
		t.Fatalf("prev rotation = %v, want 0.5 (the tick-start state)", prev.Rotation)
	}
	if prev.Scale != (geom.Vector2{X: 4, Y: 1}) {
		t.Fatalf("prev scale = %v, want (4, 1): the tick-start state with the zero axis normalized", prev.Scale)
	}

	// The next gameplay move advances curr past prev: the render pair.
	if err := entity.SetComponent(w, Transform{
		Position: geom.Vector2{X: 30, Y: 0},
		Rotation: 0.75,
		Scale:    geom.Vector2{X: 6, Y: 6},
	}); err != nil {
		t.Fatalf("move: %v", err)
	}
	runCapture(t, UpdateGlobalTransformSystem(), w)
	curr, _ := entity.Component[Transform](w)
	prev, _ = entity.Component[PrevTransform](w)
	if prev.Position.X != 20 || curr.Position.X != 30 {
		t.Fatalf("render pair = (%v, %v), want (20, 30)", prev.Position, curr.Position)
	}
	if prev.Rotation != 0.5 || curr.Rotation != 0.75 {
		t.Fatalf("render rotation pair = (%v, %v), want (0.5, 0.75)", prev.Rotation, curr.Rotation)
	}
	if prev.Scale != (geom.Vector2{X: 4, Y: 1}) || curr.Scale != (geom.Vector2{X: 6, Y: 6}) {
		t.Fatalf("render scale pair = (%v, %v), want ((4, 1), (6, 6))", prev.Scale, curr.Scale)
	}
}

func TestAddComponentTransformCompletesPair(t *testing.T) {
	w := NewWorld()
	entity, err := w.NewEntity(depTag{})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}

	pos := geom.Vector2{X: 7, Y: 9}
	attach := Transform{Position: pos, Rotation: 0.25, Scale: geom.Vector2{X: 2, Y: 3}}
	if err := entity.AddComponent(w, attach); err != nil {
		t.Fatalf("AddComponent(Transform): %v", err)
	}
	prev, ok := entity.Component[PrevTransform](w)
	if !ok {
		t.Fatal("AddComponent(Transform) must attach the pair's PrevTransform")
	}
	if prev.Position != pos {
		t.Fatalf("prev = %v, want the attach position %v", prev.Position, pos)
	}
	if prev.Rotation != 0.25 || prev.Scale != (geom.Vector2{X: 2, Y: 3}) {
		t.Fatalf("prev rotation/scale = %v/%v, want the attach state 0.25/(2, 3)", prev.Rotation, prev.Scale)
	}

	runCapture(t, UpdatePrevTransformSystem(), w)
	if err := entity.SetComponent(w, Transform{Position: geom.Vector2{X: 20, Y: 0}, Scale: geom.Vector2{X: 1, Y: 1}}); err != nil {
		t.Fatalf("move: %v", err)
	}
	runCapture(t, UpdateGlobalTransformSystem(), w)
	runCapture(t, UpdatePrevTransformSystem(), w)
	prev, _ = entity.Component[PrevTransform](w)
	if prev.Position.X != 20 {
		t.Fatalf("prev after second capture = %v, want the tick-start position", prev.Position)
	}
}

func TestAddComponentTransformKeepsExistingPrev(t *testing.T) {
	w := NewWorld()
	entity, err := w.NewEntity(PrevTransform{Position: geom.Vector2{X: 1, Y: 2}})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if err := entity.AddComponent(w, Transform{Position: geom.Vector2{X: 8, Y: 8}, Scale: geom.Vector2{X: 1, Y: 1}}); err != nil {
		t.Fatalf("AddComponent(Transform): %v", err)
	}
	prev, _ := entity.Component[PrevTransform](w)
	if prev.Position.X != 1 || prev.Position.Y != 2 {
		t.Fatalf("prev = %v, want the explicit (1, 2) preserved", prev.Position)
	}
}

func TestPrevCaptureSkipsEntitiesWithoutTransform(t *testing.T) {
	w := NewWorld()
	if _, err := w.NewEntity(depTag{}); err != nil {
		t.Fatalf("spawn: %v", err)
	}
	capture := UpdatePrevTransformSystem()
	runCapture(t, capture, w) // must not error or add PrevTransform to it
}
