package core

import (
	"fmt"
	"strings"
	"testing"
)

type position struct{ x, y float64 }
type velocity struct{ dx, dy float64 }

// rating is a validatable test component: values outside [0, 10] fail.
type rating struct{ n int }

func (r rating) Validate() error {
	if r.n < 0 || r.n > 10 {
		return fmt.Errorf("rating must be between 0 and 10")
	}
	return nil
}

func TestNewEntityHandle(t *testing.T) {
	e := NewEntity(42)
	if e.ID() != 42 {
		t.Errorf("ID() = %d, want 42", e.ID())
	}
	if NewWorld().HasEntity(e) {
		t.Error("constructing a handle must not create an entity")
	}
}

func TestComponentRoundTrip(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{x: 1, y: 2}, velocity{dx: 3, dy: 4})

	p, ok := e.Component[position](w)
	if !ok || p != (position{x: 1, y: 2}) {
		t.Errorf("Component[position] = %v, %v; want {1 2}, true", p, ok)
	}
	if v, ok := e.Component[velocity](w); !ok || v != (velocity{dx: 3, dy: 4}) {
		t.Errorf("Component[velocity] = %v, %v; want {3 4}, true", v, ok)
	}
	if _, ok := e.Component[struct{ tag int }](w); ok {
		t.Error("Component for an unregistered type should report false")
	}
}

func TestMustComponent(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{x: 7, y: 8})

	if p := e.MustComponent[position](w); p != (position{x: 7, y: 8}) {
		t.Errorf("MustComponent[position] = %v, want {7 8}", p)
	}
	mustPanic(t, "MustComponent", func() { e.MustComponent[velocity](w) })
	mustPanic(t, "MustComponent", func() { Entity{}.MustComponent[position](w) })
}

func TestHasComponent(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{})
	if !e.HasComponent[position](w) {
		t.Error("HasComponent[position] = false, want true")
	}
	if e.HasComponent[velocity](w) {
		t.Error("HasComponent[velocity] = true, want false")
	}
}

func TestSetComponent(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{x: 1})

	e.SetComponent(w, position{x: 9})
	if p, _ := e.Component[position](w); p.x != 9 {
		t.Errorf("after SetComponent, x = %v, want 9", p.x)
	}
	if err := TryVoid(func() { e.SetComponent(w, velocity{dx: 1}) }); err == nil {
		t.Error("TrySetComponent for a missing component should error")
	}
	mustPanic(t, "SetComponent", func() { e.SetComponent(w, velocity{dx: 1}) })
}

func TestNewEntityValidatesComponents(t *testing.T) {
	w := NewWorld()
	if _, err := Try(func() Entity { return w.NewEntity(rating{n: 99}) }); err == nil {
		t.Fatal("TryNewEntity accepted an invalid component")
	}
	mustPanic(t, "NewEntity", func() { w.NewEntity(rating{n: 99}) })
	e := w.NewEntity(rating{n: 5})
	if e.ID() != 1 {
		t.Fatalf("failed spawn consumed entity ID: got %d, want 1", e.ID())
	}
}

func TestComponentWritesRejectPointers(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity(position{x: 1})
	var nilPointer *velocity
	for _, value := range []*velocity{{dx: 2}, nilPointer} {
		if err := TryVoid(func() { entity.AddComponent(w, value) }); err == nil || !strings.Contains(err.Error(), "pointer") {
			t.Errorf("TryAddComponent(%v) error = %v, want pointer error", value, err)
		}
		mustPanic(t, "AddComponent", func() { entity.AddComponent(w, value) })
		if entity.HasComponent[*velocity](w) {
			t.Error("pointer component was added")
		}
		if err := TryVoid(func() { entity.SetComponent(w, value) }); err == nil || !strings.Contains(err.Error(), "pointer") {
			t.Errorf("TrySetComponent(%v) error = %v, want pointer error", value, err)
		}
	}
	if got, _ := entity.Component[position](w); got.x != 1 {
		t.Fatalf("existing component changed: %+v", got)
	}
	entity.AddComponent(w, velocity{dx: 3})
}

func TestEntityUpdateMutates(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{x: 1, y: 2})
	e.Update(w, func(p *position) { p.x += 5 })
	got, ok := e.Component[position](w)
	if !ok || got.x != 6 {
		t.Fatalf("position = %v, ok %v, want x 6", got, ok)
	}
}

func TestEntityUpdateMissingComponent(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{})
	if err := TryVoid(func() { e.Update(w, func(v *velocity) { v.dx = 1 }) }); err == nil {
		t.Fatal("TryUpdate on a missing component should error")
	}
	mustPanic(t, "Update", func() { e.Update(w, func(v *velocity) { v.dx = 1 }) })
}

func TestEntityUpdateValidatesOnWrite(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(rating{n: 5})
	err := TryVoid(func() { e.Update(w, func(r *rating) { r.n = 99 }) })
	if err == nil {
		t.Fatal("TryUpdate writing an invalid value should error")
	}
	mustPanic(t, "Update", func() { e.Update(w, func(r *rating) { r.n = 99 }) })
}
