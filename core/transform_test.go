package core

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
)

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
	capture := NewPrevTransformCapture()

	// Tick 1: the pair exists by construction; the capture snapshots it.
	runCapture(t, capture, w)

	// Gameplay moves the entity, then tick 2's capture runs FIRST:
	// prev must hold the tick-start state (10, 0.25, (2, 2)), curr the
	// moved one. The zero Y scale reads as unscaled: the snapshot
	// normalizes it to 1, or interpolation would lerp from 0.
	if err := entity.SetComponent(w, Transform{
		Position: geom.Vector2{X: 20, Y: 0},
		Rotation: 0.5,
		Scale:    geom.Vector2{X: 4, Y: 0},
	}); err != nil {
		t.Fatalf("move: %v", err)
	}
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

	// A mid-game Transform attach also attaches the pair's prev, at
	// the attach state: the entity interpolates from where it gained
	// its Transform, on its first rendered frame.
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

	// The capture then snapshots like any other entity.
	runCapture(t, NewPrevTransformCapture(), w)
	if err := entity.SetComponent(w, Transform{Position: geom.Vector2{X: 20, Y: 0}, Scale: geom.Vector2{X: 1, Y: 1}}); err != nil {
		t.Fatalf("move: %v", err)
	}
	runCapture(t, NewPrevTransformCapture(), w)
	prev, _ = entity.Component[PrevTransform](w)
	if prev.Position.X != 20 {
		t.Fatalf("prev after second capture = %v, want the tick-start position", prev.Position)
	}
}

func TestAddComponentTransformKeepsExistingPrev(t *testing.T) {
	w := NewWorld()
	// An explicit prev is authoritative: a later Transform attach
	// must not overwrite it.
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
	capture := NewPrevTransformCapture()
	runCapture(t, capture, w) // must not error or add PrevTransform to it
}

func TestEntryComponentPtrWritesThroughColumn(t *testing.T) {
	w := NewWorld()
	entity, err := w.NewEntity(
		Transform{Position: geom.Vector2{X: 1, Y: 1}, Scale: geom.Vector2{X: 1, Y: 1}},
	)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if err := entity.AddComponent(w, PrevTransform{Position: geom.Vector2{X: 0, Y: 0}}); err != nil {
		t.Fatalf("add prev: %v", err)
	}

	q := NewQuery(w).Require(Transform{}, PrevTransform{})
	for e := range q.Execute() {
		*e.ComponentPtr[PrevTransform]() = PrevTransform{Position: geom.Vector2{X: 9, Y: 9}}
	}

	prev, _ := entity.Component[PrevTransform](w)
	if prev.Position.X != 9 {
		t.Fatalf("entry pointer write did not reach storage: prev = %+v", prev)
	}
}

func TestEntryMarkChangedExceptedTypePanics(t *testing.T) {
	w := NewWorld()
	if _, err := w.NewEntity(
		Transform{Position: geom.Vector2{X: 1, Y: 1}, Scale: geom.Vector2{X: 1, Y: 1}},
		PrevTransform{Position: geom.Vector2{X: 1, Y: 1}},
	); err != nil {
		t.Fatalf("spawn: %v", err)
	}

	q := NewQuery(w).Require(Transform{}).Except(PrevTransform{})
	for e := range q.Execute() {
		if p := e.ComponentPtr[PrevTransform](); p != nil {
			t.Fatal("pointer for an Except-ed type should be nil")
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MarkChanged for an Except-ed type should panic")
		}
	}()
	for e := range q.Execute() {
		e.MarkChanged[PrevTransform]()
	}
}
