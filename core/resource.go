package core

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/Leonard-Atorough/castrum/errs"
)

// ErrResourceNotRegistered identifies a missing resource in an error.
// Use [errors.Is] to check for it.
var ErrResourceNotRegistered = errors.New("resource is not registered")

// ErrResourceProtected reports an attempt to replace a protected resource.
var ErrResourceProtected = errors.New("resource is protected")

type resourceState int

const (
	stateRegistered resourceState = iota
	stateResolving
	stateResolved
)

type resourceEntry[T any] struct {
	state     resourceState
	ctor      func(*World) (T, error)
	instance  T
	protected bool
}

// Provide registers a resource constructor, which runs on the first
// [World.Resource] request. It panics if T is already registered.
// Failed construction is retried on the next resolution attempt.
func (w *World) Provide[T any](ctor func(*World) (T, error)) {
	w.provide("World.Provide", ctor, false)
}

// ProvideEager registers a resource constructor for resolution by
// [World.ResolveEager]. The resource can also be resolved earlier by
// [World.Resource]. It panics if T is already registered.
func (w *World) ProvideEager[T any](ctor func(*World) (T, error)) {
	w.provide("World.ProvideEager", ctor, true)
}

// provide panics on a duplicate registration: registration is
// construction-phase wiring, so a duplicate is a bug.
func (w *World) provide[T any](call string, ctor func(*World) (T, error), eager bool) {
	typ := reflect.TypeFor[T]()
	if _, exists := w.entries[typ]; exists {
		panic(fmt.Sprintf("castrum: %s[%s]: already registered", call, typ))
	}

	w.entries[typ] = &resourceEntry[any]{
		state: stateRegistered,
		ctor:  func(world *World) (any, error) { return ctor(world) },
	}

	if eager {
		w.eager = append(w.eager, typ)
	}
}

// Resource returns the registered resource of type T, resolving it on first
// access. It reports false if T is not registered and panics if resolution
// fails. A successfully resolved resource can be nil. Use [Must] when the
// resource is required.
func (w *World) Resource[T any]() (T, bool) {
	typ := reflect.TypeFor[T]()
	entry, exists := w.entries[typ]
	if !exists {
		var zero T
		return zero, false
	}
	if err := w.resolve(typ); err != nil {
		panic(fmt.Sprintf("castrum: World.Resource[%s]: %v", typ, err))
	}
	if entry.instance == nil {
		var zero T
		return zero, true
	}
	return entry.instance.(T), true
}

// InsertResource stores value as the resource of type T. It panics if value
// is a nil interface or nil pointer, fails [Validatable] validation, or T is
// already registered.
func (w *World) InsertResource[T any](value T) {
	w.insertResource("World.InsertResource", value, false)
}

// InsertProtectedResource stores value as a resource that cannot be replaced.
// It has the same validation and registration requirements as
// [World.InsertResource]. Protection does not prevent mutation of the value.
func (w *World) InsertProtectedResource[T any](value T) {
	w.insertResource("World.InsertProtectedResource", value, true)
}

func (w *World) insertResource[T any](call string, value T, protected bool) {
	typ := reflect.TypeFor[T]()
	if err := validateResource(typ, value); err != nil {
		panic(fmt.Sprintf("castrum: %s[%s]: %v", call, typ, err))
	}
	if _, exists := w.entries[typ]; exists {
		panic(fmt.Sprintf("castrum: %s[%s]: already registered", call, typ))
	}
	w.entries[typ] = &resourceEntry[any]{state: stateResolved, instance: value, protected: protected}
}

// ReplaceResource replaces the resource of type T with value, discarding any
// pending constructor for T. It returns an error if T is not registered, value
// is a nil interface or nil pointer or fails [Validatable] validation, or T is
// protected or being resolved. A protected resource returns
// [ErrResourceProtected]. On error the resource registration is unchanged.
func (w *World) ReplaceResource[T any](value T) error {
	typ := reflect.TypeFor[T]()
	if err := validateResource(typ, value); err != nil {
		return err
	}
	entry, exists := w.entries[typ]
	if !exists {
		return errs.Newf("core", "World.ReplaceResource", "resource of type %s is not registered", typ)
	}
	if entry.protected {
		return errs.Wrapf("core", "World.ReplaceResource", ErrResourceProtected, "type %s", typ)
	}
	if entry.state == stateResolving {
		return errs.Newf("core", "World.ReplaceResource", "cannot replace resource of type %s while it is being resolved", typ)
	}
	w.entries[typ] = &resourceEntry[any]{state: stateResolved, instance: value}
	return nil
}

// HasResource reports whether a resource of type T is registered. It does not
// resolve the resource.
func (w *World) HasResource[T any]() bool {
	typ := reflect.TypeFor[T]()
	_, exists := w.entries[typ]
	return exists
}

// ResolveEager resolves resources registered with [World.ProvideEager], in
// registration order, although dependencies may be resolved earlier. It
// stops at and returns the first resolution error. Failed construction is
// retried on the next resolution attempt.
func (w *World) ResolveEager() error {
	for _, typ := range w.eager {
		if err := w.resolve(typ); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) resolve(key reflect.Type) error {
	entry, exists := w.entries[key]
	if !exists {
		return errs.Wrapf("core", "World.resolve", ErrResourceNotRegistered, "type %s", key)
	}

	switch entry.state {
	case stateRegistered:
		entry.state = stateResolving
		defer func() {
			if r := recover(); r != nil {
				entry.state = stateRegistered
				panic(r)
			}
		}()
		instance, err := entry.ctor(w)
		if err != nil {
			entry.state = stateRegistered
			return err
		}
		if err := validateInstance(key, instance); err != nil {
			entry.state = stateRegistered
			return err
		}
		entry.instance = instance
		entry.state = stateResolved
	case stateResolving:
		return errs.Newf("core", "World.resolve", "circular dependency detected for resource of type %s", key)
	case stateResolved:
		// already resolved, do nothing
	}

	return nil
}

func validateResource(typ reflect.Type, value any) error {
	if value == nil {
		return errs.Newf("core", "validateResource", "resource of type %s is nil", typ)
	}
	if reflect.ValueOf(value).Kind() == reflect.Pointer && reflect.ValueOf(value).IsNil() {
		return errs.Newf("core", "validateResource", "resource of type %s is a nil pointer", typ)
	}
	return validateInstance(typ, value)
}

func validateInstance(typ reflect.Type, value any) error {
	if value == nil || (reflect.ValueOf(value).Kind() == reflect.Pointer && reflect.ValueOf(value).IsNil()) {
		return nil
	}
	if v, ok := value.(Validatable); ok {
		if err := v.Validate(); err != nil {
			return errs.Wrapf("core", "validateInstance", err, "resource of type %s is invalid", typ)
		}
	}
	return nil
}
