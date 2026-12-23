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
			if tc.eager {
				w.ProvideEager(ctor)
			} else {
				w.Provide(ctor)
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
				got, ok := w.Resource[*atlas]()
				if !ok || got != original {
					t.Fatalf("Resource call %d = %p, %v; want %p", i+1, got, ok, original)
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
	if _, ok := w.Resource[*atlas](); ok {
		t.Fatal("fetching an unregistered resource should report false")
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
			w.Provide(func(*World) (fmt.Stringer, error) {
				calls++
				return tc.value, tc.err
			})
			if tc.err != nil {
				mustPanic(t, "Resource", func() { _, _ = w.Resource[fmt.Stringer]() })
				if calls != 1 {
					t.Errorf("failed provider calls = %d, want 1", calls)
				}
				return
			}
			for range 2 {
				value, ok := w.Resource[fmt.Stringer]()
				if !ok || value != tc.value {
					t.Fatalf("Resource = %#v, %v; want %#v", value, ok, tc.value)
				}
			}
			if value := Must(w.Resource[fmt.Stringer]()); value != tc.value {
				t.Errorf("Must(Resource) = %#v, want %#v", value, tc.value)
			}
			if calls != 1 {
				t.Errorf("provider calls = %d, want 1", calls)
			}
		})
	}
}

func TestMustResourceProvidedViaMust(t *testing.T) {
	w := NewWorld()
	w.Provide(func(w *World) (*atlas, error) {
		return &atlas{name: "sprites"}, nil
	})
	a := Must(w.Resource[*atlas]())
	if a.name != "sprites" {
		t.Errorf("instance = %+v, want name %q", a, "sprites")
	}
	byOK, ok := w.Resource[*atlas]()
	if !ok {
		t.Fatal("Resource after Must(Resource) reported false")
	}
	if byOK != a {
		t.Error("Must(Resource) and Resource must return the same instance")
	}
}

func TestMustResourceAbsentPanicsViaMust(t *testing.T) {
	w := NewWorld()
	defer func() {
		if recover() == nil {
			t.Fatal("MustResource of an unregistered type should panic")
		}
	}()
	Must(w.Resource[*atlas]())
}

func TestProvideDuplicateRejected(t *testing.T) {
	w := NewWorld()
	w.Provide(func(w *World) (*atlas, error) {
		return &atlas{name: "first"}, nil
	})
	mustPanic(t, "Provide", func() {
		w.Provide(func(w *World) (*atlas, error) {
			return &atlas{name: "second"}, nil
		})
	})

	a, ok := w.Resource[*atlas]()
	if !ok {
		t.Fatal("Resource after rejected duplicate reported false")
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

	w.InsertResource(&atlas{name: "first"})
	if !w.HasResource[*atlas]() {
		t.Fatal("HasResource reports a registered type as absent")
	}
	mustPanic(t, "InsertResource", func() { w.InsertResource(&atlas{name: "second"}) })

	if err := w.ReplaceResource(&atlas{name: "replaced"}); err != nil {
		t.Fatalf("ReplaceResource: %v", err)
	}
	a, ok := w.Resource[*atlas]()
	if !ok {
		t.Fatal("Resource after replace reported false")
	}
	if a.name != "replaced" {
		t.Errorf("instance = %q, want replaced", a.name)
	}
}

func TestProtectedResource(t *testing.T) {
	w := NewWorld()
	original := &atlas{name: "original"}
	w.InsertProtectedResource(original)
	mustPanic(t, "InsertResource", func() { w.InsertResource(&atlas{name: "duplicate"}) })
	mustPanic(t, "InsertProtectedResource", func() { w.InsertProtectedResource(&atlas{name: "duplicate"}) })
	for range 2 {
		if err := w.ReplaceResource(&atlas{name: "replacement"}); !errors.Is(err, ErrResourceProtected) {
			t.Fatalf("ReplaceResource = %v, want ErrResourceProtected", err)
		}
		if got := Must(w.Resource[*atlas]()); got != original {
			t.Fatalf("resource = %p, want original %p", got, original)
		}
	}
	original.name = "updated"
	if got := Must(w.Resource[*atlas]()).name; got != "updated" {
		t.Fatalf("protected resource mutation = %q, want updated", got)
	}
}

func TestInsertProtectedResourceRejectsInvalid(t *testing.T) {
	w := NewWorld()
	mustPanic(t, "InsertProtectedResource", func() { w.InsertProtectedResource((*atlas)(nil)) })
	if w.HasResource[*atlas]() {
		t.Fatal("invalid protected resource was registered")
	}
	mustPanic(t, "InsertProtectedResource", func() { w.InsertProtectedResource(invalidResource{}) })
	if w.HasResource[invalidResource]() {
		t.Fatal("resource failing validation was registered")
	}
	w.InsertResource(&atlas{})
	if err := w.ReplaceResource(&atlas{name: "replacement"}); err != nil {
		t.Fatalf("ordinary resource replacement: %v", err)
	}
}

func TestCtorFailureNotCached(t *testing.T) {
	w := NewWorld()
	ctors := 0
	failing := true
	w.Provide(func(w *World) (*atlas, error) {
		ctors++
		if failing {
			return nil, errors.New("boom")
		}
		return &atlas{name: "recovered"}, nil
	})

	mustPanic(t, "Resource", func() { _, _ = w.Resource[*atlas]() })
	failing = false
	a, ok := w.Resource[*atlas]()
	if !ok {
		t.Fatal("retry after transient failure reported false")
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
	w.Provide(func(w *World) (*atlas, error) {
		ctors++
		if ctors == 1 {
			panic("ctor exploded")
		}
		return &atlas{name: "recovered"}, nil
	})

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panicking ctor should propagate its panic")
			}
		}()
		_, _ = w.Resource[*atlas]()
	}()

	a, ok := w.Resource[*atlas]()
	if !ok {
		t.Fatal("Resource after ctor panic reported false, want recovery (not a circular-dependency error)")
	}
	if a.name != "recovered" {
		t.Errorf("instance = %q, want recovered construction", a.name)
	}
}

func TestCircularDependencyDetected(t *testing.T) {
	w := NewWorld()
	w.Provide(func(w *World) (*resourceDepA, error) {
		if _, ok := w.Resource[*depB](); !ok {
			return nil, errors.New("depB unavailable")
		}
		return &resourceDepA{}, nil
	})
	w.Provide(func(w *World) (*depB, error) {
		if _, ok := w.Resource[*resourceDepA](); !ok {
			return nil, errors.New("depA unavailable")
		}
		return &depB{}, nil
	})

	mustPanic(t, "Resource", func() { _, _ = w.Resource[*resourceDepA]() })
}

func TestLazyDependencyChain(t *testing.T) {
	w := NewWorld()
	bCtors := 0
	w.Provide(func(w *World) (*depB, error) {
		bCtors++
		return &depB{}, nil
	})
	w.Provide(func(w *World) (*resourceDepA, error) {
		if _, ok := w.Resource[*depB](); !ok {
			return nil, errors.New("depB unavailable")
		}
		return &resourceDepA{}, nil
	})

	if bCtors != 0 {
		t.Fatalf("dependency constructed before dependent: %d ctor calls", bCtors)
	}
	if _, ok := w.Resource[*resourceDepA](); !ok {
		t.Fatal("Resource depA reported false")
	}
	if bCtors != 1 {
		t.Errorf("dependency ctor calls = %d, want 1", bCtors)
	}
}

func TestResolveEagerStopsAtFirstFailure(t *testing.T) {
	w := NewWorld()
	w.ProvideEager(func(w *World) (*eagerFail, error) {
		return nil, errors.New("eager boom")
	})
	secondCtors := 0
	w.ProvideEager(func(w *World) (*eagerSecond, error) {
		secondCtors++
		return &eagerSecond{}, nil
	})

	if err := w.ResolveEager(); err == nil {
		t.Fatal("ResolveEager should fail on the first failing resource")
	}
	if secondCtors != 0 {
		t.Errorf("second ctor calls = %d, want 0 (resolution stops at first failure)", secondCtors)
	}
}
