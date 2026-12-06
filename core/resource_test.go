package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

type atlas struct{ name string }
type resourceDepA struct{}
type depB struct{}
type eagerFail struct{}
type eagerSecond struct{}
type invalidResource struct{}

func (invalidResource) Validate() error { return errors.New("invalid resource") }

func TestResourceResolutionLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		eager bool
	}{
		{"lazy", false},
		{"eager", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorld()
			original := &atlas{name: "sprites"}
			ctors := 0
			ctor := func(world *World) (*atlas, error) {
				if world != w {
					t.Error("ctor did not receive the owning world")
				}
				ctors++
				return original, nil
			}
			var err error
			if tc.eager {
				err = w.ProvideEager(ctor)
			} else {
				err = w.Provide(ctor)
			}
			if err != nil {
				t.Fatalf("register: %v", err)
			}
			if ctors != 0 {
				t.Fatalf("constructed at registration: %d ctor calls", ctors)
			}
			if tc.eager {
				if err := w.ResolveEager(); err != nil {
					t.Fatalf("ResolveEager: %v", err)
				}
				if ctors != 1 {
					t.Fatalf("ctor calls after ResolveEager = %d, want 1", ctors)
				}
			}
			for i := range 2 {
				got, err := w.Resource[*atlas]()
				if err != nil || got != original {
					t.Fatalf("Resource call %d = %p, %v; want %p", i+1, got, err, original)
				}
				if ctors != 1 {
					t.Fatalf("ctor calls after Resource call %d = %d, want 1", i+1, ctors)
				}
			}
		})
	}
}

func TestResourceNotRegistered(t *testing.T) {
	w := NewWorld()
	_, err := w.Resource[*atlas]()
	if err == nil {
		t.Fatal("fetching an unregistered resource should error")
	}
	if !strings.Contains(err.Error(), "not registered") {
		t.Errorf("error = %q, want it to name the missing type", err)
	}
}

func TestInterfaceResourceResolution(t *testing.T) {
	providerErr := errors.New("provider failed")
	for _, tc := range []struct {
		name  string
		value fmt.Stringer
		err   error
	}{
		{"nil interface", nil, nil},
		{"typed nil", (*strings.Builder)(nil), nil},
		{"non-nil interface", &strings.Builder{}, nil},
		{"provider error", nil, providerErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorld()
			calls := 0
			if err := w.Provide(func(*World) (fmt.Stringer, error) {
				calls++
				return tc.value, tc.err
			}); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				value, err := w.Resource[fmt.Stringer]()
				if value != tc.value || !errors.Is(err, tc.err) {
					t.Fatalf("Resource = %#v, %v; want %#v, %v", value, err, tc.value, tc.err)
				}
			}
			if tc.err == nil {
				if value := w.MustResource[fmt.Stringer](); value != tc.value {
					t.Errorf("MustResource = %#v, want %#v", value, tc.value)
				}
				if calls != 1 {
					t.Errorf("provider calls = %d, want 1", calls)
				}
			} else if calls != 2 {
				t.Errorf("failed provider calls = %d, want 2", calls)
			}
		})
	}
}

func TestMustResourceProvided(t *testing.T) {
	w := NewWorld()
	if err := w.Provide(func(w *World) (*atlas, error) {
		return &atlas{name: "sprites"}, nil
	}); err != nil {
		t.Fatalf("Provide: %v", err)
	}
	a := w.MustResource[*atlas]()
	if a.name != "sprites" {
		t.Errorf("instance = %+v, want name %q", a, "sprites")
	}
	byErr, err := w.Resource[*atlas]()
	if err != nil {
		t.Fatalf("Resource after MustResource: %v", err)
	}
	if byErr != a {
		t.Error("MustResource and Resource must return the same instance")
	}
}

func TestMustResourceAbsentPanics(t *testing.T) {
	w := NewWorld()
	defer func() {
		if recover() == nil {
			t.Fatal("MustResource of an unregistered type should panic")
		}
	}()
	w.MustResource[*atlas]()
}

func TestProvideDuplicateRejected(t *testing.T) {
	w := NewWorld()
	if err := w.Provide(func(w *World) (*atlas, error) {
		return &atlas{name: "first"}, nil
	}); err != nil {
		t.Fatalf("first Provide: %v", err)
	}
	err := w.Provide(func(w *World) (*atlas, error) {
		return &atlas{name: "second"}, nil
	})
	if err == nil {
		t.Fatal("duplicate Provide should return an error")
	}
	if !strings.Contains(err.Error(), "already registered") {
		t.Errorf("error = %q, want it to say already registered", err)
	}

	a, err := w.Resource[*atlas]()
	if err != nil {
		t.Fatalf("Resource after rejected duplicate: %v", err)
	}
	if a.name != "first" {
		t.Errorf("instance = %q, want the first registration kept", a.name)
	}
}

func TestInsertAndReplaceResource(t *testing.T) {
	w := NewWorld()
	if w.HasResource[*atlas]() {
		t.Fatal("HasResource reports an unregistered type")
	}
	if err := w.ReplaceResource(&atlas{name: "missing"}); err == nil {
		t.Fatal("ReplaceResource on an unregistered type should return an error")
	}

	if err := w.InsertResource(&atlas{name: "first"}); err != nil {
		t.Fatalf("InsertResource: %v", err)
	}
	if !w.HasResource[*atlas]() {
		t.Fatal("HasResource reports a registered type as absent")
	}
	if err := w.InsertResource(&atlas{name: "second"}); err == nil {
		t.Fatal("duplicate InsertResource should return an error")
	}

	if err := w.ReplaceResource(&atlas{name: "replaced"}); err != nil {
		t.Fatalf("ReplaceResource: %v", err)
	}
	a, err := w.Resource[*atlas]()
	if err != nil {
		t.Fatalf("Resource after replace: %v", err)
	}
	if a.name != "replaced" {
		t.Errorf("instance = %q, want replaced", a.name)
	}
}

func TestProtectedResource(t *testing.T) {
	w := NewWorld()
	original := &atlas{name: "original"}
	if err := w.InsertProtectedResource(original); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertResource(&atlas{name: "duplicate"}); err == nil {
		t.Fatal("duplicate insertion succeeded")
	}
	if err := w.InsertProtectedResource(&atlas{name: "duplicate"}); err == nil {
		t.Fatal("duplicate protected insertion succeeded")
	}
	for range 2 {
		if err := w.ReplaceResource(&atlas{name: "replacement"}); !errors.Is(err, ErrResourceProtected) {
			t.Fatalf("ReplaceResource = %v, want ErrResourceProtected", err)
		}
		if got := w.MustResource[*atlas](); got != original {
			t.Fatalf("resource = %p, want original %p", got, original)
		}
	}
	original.name = "updated"
	if got := w.MustResource[*atlas]().name; got != "updated" {
		t.Fatalf("protected resource mutation = %q, want updated", got)
	}
}

func TestInsertProtectedResourceRejectsInvalid(t *testing.T) {
	w := NewWorld()
	if err := w.InsertProtectedResource((*atlas)(nil)); err == nil {
		t.Fatal("protected insertion accepted a nil pointer")
	}
	if w.HasResource[*atlas]() {
		t.Fatal("invalid protected resource was registered")
	}
	if err := w.InsertProtectedResource(invalidResource{}); err == nil {
		t.Fatal("protected insertion accepted an invalid resource")
	}
	if w.HasResource[invalidResource]() {
		t.Fatal("resource failing validation was registered")
	}
	if err := w.InsertResource(&atlas{}); err != nil {
		t.Fatalf("insertion after rejection: %v", err)
	}
	if err := w.ReplaceResource(&atlas{name: "replacement"}); err != nil {
		t.Fatalf("ordinary resource replacement: %v", err)
	}
}

func TestCtorFailureNotCached(t *testing.T) {
	w := NewWorld()
	ctors := 0
	failing := true
	if err := w.Provide(func(w *World) (*atlas, error) {
		ctors++
		if failing {
			return nil, errors.New("boom")
		}
		return &atlas{name: "recovered"}, nil
	}); err != nil {
		t.Fatalf("Provide: %v", err)
	}

	if _, err := w.Resource[*atlas](); err == nil {
		t.Fatal("failing ctor should surface its error")
	}
	failing = false
	a, err := w.Resource[*atlas]()
	if err != nil {
		t.Fatalf("retry after transient failure: %v", err)
	}
	if a.name != "recovered" {
		t.Errorf("instance = %q, want recovered construction", a.name)
	}
	if ctors != 2 {
		t.Errorf("ctor calls = %d, want 2 (failure not cached)", ctors)
	}
}

func TestCtorPanicResetsState(t *testing.T) {
	w := NewWorld()
	ctors := 0
	if err := w.Provide(func(w *World) (*atlas, error) {
		ctors++
		if ctors == 1 {
			panic("ctor exploded")
		}
		return &atlas{name: "recovered"}, nil
	}); err != nil {
		t.Fatalf("Provide: %v", err)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panicking ctor should propagate its panic")
			}
		}()
		_, _ = w.Resource[*atlas]()
	}()

	a, err := w.Resource[*atlas]()
	if err != nil {
		t.Fatalf("Resource after ctor panic = %v, want recovery (not a circular-dependency error)", err)
	}
	if a.name != "recovered" {
		t.Errorf("instance = %q, want recovered construction", a.name)
	}
}

func TestCircularDependencyDetected(t *testing.T) {
	w := NewWorld()
	if err := w.Provide(func(w *World) (*resourceDepA, error) {
		_, err := w.Resource[*depB]()
		if err != nil {
			return nil, err
		}
		return &resourceDepA{}, nil
	}); err != nil {
		t.Fatalf("Provide depA: %v", err)
	}
	if err := w.Provide(func(w *World) (*depB, error) {
		_, err := w.Resource[*resourceDepA]()
		if err != nil {
			return nil, err
		}
		return &depB{}, nil
	}); err != nil {
		t.Fatalf("Provide depB: %v", err)
	}

	_, err := w.Resource[*resourceDepA]()
	if err == nil {
		t.Fatal("circular dependency should error")
	}
	if !strings.Contains(err.Error(), "circular") {
		t.Errorf("error = %q, want it to name the cycle", err)
	}
}

func TestLazyDependencyChain(t *testing.T) {
	w := NewWorld()
	bCtors := 0
	if err := w.Provide(func(w *World) (*depB, error) {
		bCtors++
		return &depB{}, nil
	}); err != nil {
		t.Fatalf("Provide depB: %v", err)
	}
	if err := w.Provide(func(w *World) (*resourceDepA, error) {
		if _, err := w.Resource[*depB](); err != nil {
			return nil, err
		}
		return &resourceDepA{}, nil
	}); err != nil {
		t.Fatalf("Provide depA: %v", err)
	}

	if bCtors != 0 {
		t.Fatalf("dependency constructed before dependent: %d ctor calls", bCtors)
	}
	if _, err := w.Resource[*resourceDepA](); err != nil {
		t.Fatalf("Resource depA: %v", err)
	}
	if bCtors != 1 {
		t.Errorf("dependency ctor calls = %d, want 1", bCtors)
	}
}

func TestResolveEagerStopsAtFirstFailure(t *testing.T) {
	w := NewWorld()
	if err := w.ProvideEager(func(w *World) (*eagerFail, error) {
		return nil, errors.New("eager boom")
	}); err != nil {
		t.Fatalf("ProvideEager eagerFail: %v", err)
	}
	secondCtors := 0
	if err := w.ProvideEager(func(w *World) (*eagerSecond, error) {
		secondCtors++
		return &eagerSecond{}, nil
	}); err != nil {
		t.Fatalf("ProvideEager eagerSecond: %v", err)
	}

	if err := w.ResolveEager(); err == nil {
		t.Fatal("ResolveEager should fail on the first failing resource")
	}
	if secondCtors != 0 {
		t.Errorf("second ctor calls = %d, want 0 (resolution stops at first failure)", secondCtors)
	}
}
