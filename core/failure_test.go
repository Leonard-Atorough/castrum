package core

import (
	"errors"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/errs"
)

func TestTryConvertsFailureToError(t *testing.T) {
	w := NewWorld()
	// valid call: no error
	e, err := Try(func() Entity { return w.NewEntity(position{x: 1}) })
	if err != nil || !w.HasEntity(e) {
		t.Fatalf("Try valid = %v, %v", e, err)
	}
	// invalid component: declared failure becomes an error
	_, err = Try(func() Entity { return w.NewEntity(rating{n: 99}) })
	if err == nil {
		t.Fatal("Try should convert the panic to an error")
	}
	var f Failure
	if !errors.As(err, &f) {
		t.Fatalf("error should unwrap to Failure, got %T", err)
	}
	if f.Call != "World.NewEntity" {
		t.Errorf("Failure.Call = %q, want World.NewEntity", f.Call)
	}
	if !strings.Contains(err.Error(), "rating must be between 0 and 10") {
		t.Errorf("error = %v, want the underlying validation message", err)
	}
	// interop: the embedded errs.Frame is reachable via errors.As and errs.Chain
	var frame errs.Frame
	if !errors.As(err, &frame) {
		t.Fatal("errors.As should reach the embedded errs.Frame")
	}
	if chain := errs.Chain(err); len(chain) == 0 || chain[0].Call != "World.NewEntity" {
		t.Fatalf("errs.Chain = %v, want outermost frame World.NewEntity", chain)
	}
}

func TestTryRepanicsBugs(t *testing.T) {
	w := NewWorld()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("a bug panic must propagate through Try")
		}
		if _, ok := r.(Failure); ok {
			t.Fatal("Try swallowed a bug as a Failure")
		}
	}()
	Try(func() Entity {
		var p *int
		_ = *p // nil dereference: a bug, not a declared failure
		return w.NewEntity()
	})
}

func TestTryRunOnVoidMethod(t *testing.T) {
	w := NewWorld()
	e := w.NewEntity(position{x: 1})
	if err := TryVoid(func() { e.Update(w, func(p *position) { p.x = 9 }) }); err != nil {
		t.Fatalf("TryRun valid: %v", err)
	}
	if p, _ := e.Component[position](w); p.x != 9 {
		t.Fatalf("x = %v, want 9", p.x)
	}
	// dead entity: declared failure becomes an error
	dead := NewEntity(999)
	err := TryVoid(func() { dead.Update(w, func(p *position) {}) })
	if err == nil {
		t.Fatal("TryRun on dead entity should error")
	}
	var f Failure
	if !errors.As(err, &f) || f.Call != "Entity.Update" {
		t.Fatalf("err = %v, want Failure from Entity.Update", err)
	}
}

func TestTryDoesNotCatchInvariantPanics(t *testing.T) {
	w := NewWorld()
	w.NewEntity(position{})
	q := NewQuery1[position](w)
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("invariant panic should propagate through Try")
		}
		if _, ok := r.(Failure); ok {
			t.Fatal("Try swallowed an invariant violation as a Failure")
		}
	}()
	// Structural mutation during query iteration is a fatal invariant
	// violation: bare panic, not Failure, so Try must re-panic it.
	Try(func() any {
		for range q.Execute() {
			w.NewEntity(velocity{})
		}
		return nil
	})
}

func TestFailureErrorFormat(t *testing.T) {
	f := Failure{errs.Newf("core", "World.NewEntity", "bad component")}
	if got := f.Error(); got != "castrum: World.NewEntity: bad component" {
		t.Errorf("Error() = %q", got)
	}
	if !errors.Is(f, f.Frame) {
		t.Error("errors.Is should reach the embedded frame")
	}
}
