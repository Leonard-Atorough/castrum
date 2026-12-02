package castrum_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
)

type testFeature struct {
	events *[]string
	err    error
}

func (f testFeature) Register(r *core.Registrar) error {
	if f.err != nil {
		return f.err
	}
	if err := r.InsertResource(f.events); err != nil {
		return err
	}
	return r.AddSystem(core.PhaseStartup, "test.feature", func(ctx *core.Context) error {
		events, err := ctx.World.Resource[*[]string]()
		if err != nil {
			return err
		}
		*events = append(*events, "startup")
		return nil
	})
}

type systemFeature struct {
	register func(*core.Registrar) error
}

func (f systemFeature) Register(r *core.Registrar) error {
	return f.register(r)
}

func TestWithFeature(t *testing.T) {
	var events []string
	g := castrum.New(castrum.WithFeature(testFeature{events: &events}))
	if len(events) != 0 {
		t.Fatal("feature system ran during registration")
	}
	if err := g.Startup(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0] != "startup" {
		t.Fatalf("events = %v, want [startup]", events)
	}
}

func TestWithFeatureErrors(t *testing.T) {
	want := errors.New("feature failed")
	for _, tt := range []struct {
		name    string
		feature core.Feature
		want    string
		cause   error
	}{
		{"nil", nil, "feature must not be nil", nil},
		{"failure", testFeature{err: want}, "castrum_test.testFeature", want},
		{"duplicate audio", audio.Feature{}, "already registered", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if got == nil || !strings.Contains(fmt.Sprint(got), tt.want) {
					t.Fatalf("panic = %v, want %q", got, tt.want)
				}
				if tt.cause != nil {
					err, ok := got.(error)
					if !ok || !errors.Is(err, tt.cause) {
						t.Fatalf("panic = %v, want cause %v", got, tt.cause)
					}
				}
			}()
			castrum.New(castrum.WithFeature(tt.feature))
		})
	}
}

func TestFeatureSystemBoundaries(t *testing.T) {
	var events []string
	f := systemFeature{register: func(r *core.Registrar) error {
		system := func(name string) core.SystemFunc {
			return func(*core.Context) error {
				events = append(events, name)
				return nil
			}
		}
		if err := r.AddSystemLast(core.PhaseStartup, "test.last", system("last")); err != nil {
			return err
		}
		if err := r.AddSystem(core.PhaseStartup, "test.regular", system("regular")); err != nil {
			return err
		}
		return r.AddSystemFirst(core.PhaseStartup, "test.first", system("first"))
	}}
	g := castrum.New(castrum.WithFeature(f))
	if err := g.Startup(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(events, ",") != "first,regular,last" {
		t.Fatalf("events = %v, want [first regular last]", events)
	}
}

func TestFeatureRejectsInvalidBoundarySystem(t *testing.T) {
	for _, tt := range []struct {
		name     string
		register func(*core.Registrar) error
		want     string
	}{
		{"phase", func(r *core.Registrar) error {
			return r.AddSystemFirst(core.Phase(-1), "invalid", func(*core.Context) error { return nil })
		}, "invalid phase"},
		{"nil", func(r *core.Registrar) error {
			return r.AddSystemLast(core.PhaseFrame, "invalid", nil)
		}, "must not be nil"},
		{"duplicate", func(r *core.Registrar) error {
			return r.AddSystemLast(core.PhaseFrame, audio.SystemName, func(*core.Context) error { return nil })
		}, "closing system already registered"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if got == nil || !strings.Contains(fmt.Sprint(got), tt.want) {
					t.Fatalf("panic = %v, want %q", got, tt.want)
				}
			}()
			castrum.New(castrum.WithFeature(systemFeature{register: tt.register}))
		})
	}
}
