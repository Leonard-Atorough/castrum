package core

import (
	"errors"
	"fmt"
	"github.com/Leonard-Atorough/castrum/errs"
	"reflect"
)

// ErrResourceNotRegistered identifies a request for an unregistered resource.
// It may also occur in a constructor's error chain; use [errors.Is] to check.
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

// Provide registers a resource constructor. The resource is created on its
// first [World.Resource] request; a failed constructor is retried on the next
// request. Provide returns an error if T is already registered.
func (w *World) Provide[T any](ctor func(*World) (T, error)) error {
	return w.provide(ctor, false)
}

// ProvideEager registers a resource constructor for resolution by
// [World.ResolveEager] or the first [World.Resource] request, whichever comes
// first. It returns an error if T is already registered.
func (w *World) ProvideEager[T any](ctor func(*World) (T, error)) error {
	return w.provide(ctor, true)
}

func (w *World) provide[T any](ctor func(*World) (T, error), eager bool) error {
	typ := reflect.TypeFor[T]()
	if _, exists := w.entries[typ]; exists {
		return errs.Newf("core", "World.provide", "resource of type %s is already registered", typ)
	}

	w.entries[typ] = &resourceEntry[any]{
		state: stateRegistered,
		ctor:  func(world *World) (any, error) { return ctor(world) },
	}

	if eager {
		w.eager = append(w.eager, typ)
	}

	return nil
}

// Resource returns the registered resource of type T, resolving it on first
// access. It returns [ErrResourceNotRegistered] if T is not registered, or
// an error if construction or validation fails. A successful nil interface
// result is returned as the zero value of T; a typed nil is returned as-is.
func (w *World) Resource[T any]() (T, error) {
	typ := reflect.TypeFor[T]()

	if err := w.resolve(typ); err != nil {
		var zero T
		return zero, err
	}
	entry := w.entries[typ]
	if entry.instance == nil {
		var zero T
		return zero, nil
	}

	return entry.instance.(T), nil
}

// MustResource returns the resource of type T, panicking if it is not
// registered or cannot be resolved. A successfully resolved nil is returned.
// Use [World.Resource] when absence or construction failure needs handling.
func (w *World) MustResource[T any]() T {
	value, err := w.Resource[T]()
	if err != nil {
		panic(fmt.Sprintf("castrum: MustResource[%s]: %v", reflect.TypeFor[T](), err))
	}
	return value
}

// InsertResource stores value as the resource of type T. It returns an error
// if value is a nil interface or nil pointer, fails validation, or T is
// already registered.
func (w *World) InsertResource[T any](value T) error {
	return w.insertResource(value, false)
}

// InsertProtectedResource stores value as a resource that cannot be replaced.
// It returns an error if value is a nil interface or nil pointer, fails
// validation, or T is already registered. Protection does not prevent
// mutation of the stored value.
func (w *World) InsertProtectedResource[T any](value T) error {
	return w.insertResource(value, true)
}

func (w *World) insertResource[T any](value T, protected bool) error {
	typ := reflect.TypeFor[T]()
	if err := validateResource(typ, value); err != nil {
		return err
	}
	if _, exists := w.entries[typ]; exists {
		return errs.Newf("core", "World.insertResource", "resource of type %s is already registered", typ)
	}
	w.entries[typ] = &resourceEntry[any]{state: stateResolved, instance: value, protected: protected}
	return nil
}

// ReplaceResource replaces the resource of type T with value, discarding any
// pending constructor for T. It returns an error if T is not registered, value
// is a nil interface or nil pointer or fails validation, or T is protected or
// being resolved. A protected resource returns [ErrResourceProtected]. On
// error the world is unchanged.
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
// registration order. It stops at and returns the first resolution error.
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
