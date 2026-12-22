package core

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

const defaultEagerCapacity = 8

// World owns a game's entities, components, and resources. Create one with
// [NewWorld].
//
// Do not create or destroy entities or add or remove components while
// iterating a query. Systems can use [Context.Commands] to defer those
// changes.
//
// A World is not safe for concurrent use. In a running game, access it from
// the engine goroutine, including from systems. To do work on another
// goroutine, copy the needed data and return results to the engine goroutine.
// The asset loader's loading API is safe to call from other goroutines.
type World struct {
	// entries holds every registered resource by its type, from
	// registration through resolution.
	entries map[reflect.Type]*resourceEntry[any]
	// eager lists the resource types registered eagerly, in
	// registration order, for ResolveEager.
	eager []reflect.Type

	archetypes *ecs.Service
}

// NewWorld returns an empty world.
func NewWorld() *World {
	return &World{
		entries:    make(map[reflect.Type]*resourceEntry[any]),
		eager:      make([]reflect.Type, 0, defaultEagerCapacity),
		archetypes: ecs.NewService(),
	}
}

// NewEntity creates an entity with the given components and returns its
// handle. Components must be non-nil, non-pointer values that pass
// validation. Adding a [Transform] also adds a missing [WorldTransform] and
// [PrevTransform]; the previous transform is initialized from the local
// transform.
//
// NewEntity panics if a component is nil, is a pointer, or fails
// [Validatable] validation, or if entity IDs are exhausted. Use
// [World.TryNewEntity] when components come from runtime data.
func (w *World) NewEntity(components ...any) Entity {
	entity, err := w.TryNewEntity(components...)
	return must("World.NewEntity", entity, err)
}

// TryNewEntity is [World.NewEntity] with an error return instead of a panic.
// It returns the zero entity and the error on failure, creating nothing.
func (w *World) TryNewEntity(components ...any) (Entity, error) {
	components = createTransformComponents(components)

	if err := validateComponents(components); err != nil {
		return Entity{}, errs.Wrap("core", "World.TryNewEntity", err)
	}
	id, err := w.archetypes.Create(componentTypes(components), components)
	if err != nil {
		return Entity{}, errs.Wrap("core", "World.TryNewEntity", err)
	}
	return NewEntity(id), nil
}

// NewEntities creates count entities with the same components and returns
// their handles. Count must be positive. Components must be non-nil,
// non-pointer values that pass validation. Transform handling matches
// [World.NewEntity]. Each entity receives a shallow copy of each component;
// referenced data remains shared.
//
// NewEntities panics if count is not positive or if creation fails as
// described by [World.NewEntity]. Use [World.TryNewEntities] to handle errors.
func (w *World) NewEntities(count int, components ...any) []Entity {
	entities, err := w.TryNewEntities(count, components...)
	return must("World.NewEntities", entities, err)
}

// TryNewEntities is [World.NewEntities] with an error return instead of a
// panic. If creation fails, it returns an error and no handles, and creates
// no entities.
func (w *World) TryNewEntities(count int, components ...any) ([]Entity, error) {
	if count <= 0 {
		return nil, errs.Newf("core", "World.TryNewEntities", "count must be positive, got %d", count)
	}

	components = createTransformComponents(components)
	if err := validateComponents(components); err != nil {
		return nil, errs.Wrap("core", "World.TryNewEntities", err)
	}
	ids, err := w.archetypes.CreateBatch(count, componentTypes(components), components)
	if err != nil {
		return nil, errs.Wrap("core", "World.TryNewEntities", err)
	}
	entities := make([]Entity, len(ids))
	for i, id := range ids {
		entities[i] = NewEntity(id)
	}
	return entities, nil
}

// HasEntity reports whether entity identifies a live entity in the world.
func (w *World) HasEntity(entity Entity) bool {
	return w.archetypes.HasEntity(entity.id)
}

// DestroyEntity removes entity and all its components. It removes entity from
// its parent's children and detaches its live children, which remain in the
// world. A detached child's world transform is decomposed into its local
// [Transform], if it has one. To destroy descendants as well, use
// [Commands.DestroyTree].
//
// DestroyEntity panics if entity is not live or destruction fails. Use
// [World.TryDestroyEntity] to handle errors, or [Commands.Destroy] to defer
// destruction until a flush.
func (w *World) DestroyEntity(entity Entity) {
	must("World.DestroyEntity", entity, w.TryDestroyEntity(entity))
}

// TryDestroyEntity is [World.DestroyEntity] with an error return instead of a
// panic. If destruction fails, hierarchy changes already made are not rolled
// back.
func (w *World) TryDestroyEntity(entity Entity) error {
	if p, ok := entity.Component[Parent](w); ok {
		if err := removeChild(w, p.Entity, entity); err != nil {
			return errs.Wrap("core", "World.TryDestroyEntity", err)
		}
	}
	if children, ok := entity.Component[Children](w); ok {
		for _, child := range slices.Clone(children.Entities) {
			if w.HasEntity(child) {
				if err := orphanChild(w, child); err != nil {
					return errs.Wrap("core", "World.TryDestroyEntity", err)
				}
			}
		}
	}
	res := w.archetypes.Destroy(entity.id)
	return errs.Wrap("core", "World.TryDestroyEntity", res.Error)
}

// DestroyEntities removes entities in order. It panics at the first entity
// that does not identify a live entity; entities removed before that remain
// destroyed, and later entities are unchanged. Use [World.TryDestroyEntities]
// to return the error instead.
func (w *World) DestroyEntities(entities []Entity) {
	for _, entity := range entities {
		w.DestroyEntity(entity)
	}
}

// TryDestroyEntities is [World.DestroyEntities] with an error return instead
// of a panic. Entities removed before an error remain destroyed; later entities
// are unchanged.
func (w *World) TryDestroyEntities(entities []Entity) error {
	for _, entity := range entities {
		if err := w.TryDestroyEntity(entity); err != nil {
			return errs.Wrap("core", "World.TryDestroyEntities", err)
		}
	}
	return nil
}

// must panics with a breadcrumb message when err is non-nil and returns v
// otherwise.
func must[T any](call string, v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("castrum: %s: %v", call, err))
	}
	return v
}

func createTransformComponents(components []any) []any {
	var transform Transform
	var world WorldTransform
	hasTransform, hasPrev, hasWorld := false, false, false
	for _, c := range components {
		switch c := c.(type) {
		case Transform:
			transform = c
			hasTransform = true
		case PrevTransform:
			hasPrev = true
		case WorldTransform:
			world = c
			hasWorld = true
		}
	}
	if !hasTransform {
		return components
	}
	if !hasWorld {
		world = WorldTransform(transform.Matrix())
	}
	grown := make([]any, len(components), len(components)+2)
	copy(grown, components)
	if !hasWorld {
		grown = append(grown, world)
	}
	if !hasPrev {
		grown = append(grown, transform.localSnapshot())
	}
	return grown
}

func validateComponents(components []any) error {
	for i, c := range components {
		if c == nil {
			return errs.Newf("core", "validateComponents", "component at index %d is nil", i)
		}
		if err := validateComponentPointer(c); err != nil {
			return errs.Wrapf("core", "validateComponents", err, "component at index %d", i)
		}
		if v, ok := c.(Validatable); ok {
			if err := v.Validate(); err != nil {
				return errs.Wrapf("core", "validateComponents", err, "component at index %d (%T)", i, c)
			}
		}
	}
	return nil
}

func validateComponentPointer(component any) error {
	if typ := reflect.TypeOf(component); typ != nil && typ.Kind() == reflect.Pointer {
		return errs.Newf("core", "validateComponentPointer", "component %T is a pointer", component)
	}
	return nil
}

func componentTypes(components []any) []reflect.Type {
	types := make([]reflect.Type, len(components))
	for i, c := range components {
		types[i] = reflect.TypeOf(c)
	}
	return types
}
