package core

import (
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
// [Validatable] validation, or if entity IDs are exhausted. When components
// come from runtime data, use [ValidateComponents] to check the supplied
// values before creating the entity. Generated components are also validated.
func (w *World) NewEntity(components ...any) Entity {
	components = createTransformComponents(components)

	if err := validateComponents(components); err != nil {
		fail("World.NewEntity", errs.Wrap("core", "World.NewEntity", err))
	}
	id, err := w.archetypes.Create(componentTypes(components), components)
	if err != nil {
		fail("World.NewEntity", errs.Wrap("core", "World.NewEntity", err))
	}
	return NewEntity(id)
}

// NewEntities creates count entities with the same components and returns
// their handles. Each receives a shallow copy of each component; referenced
// data remains shared. Component and transform rules match [World.NewEntity].
// It panics if count is not positive or creation fails.
func (w *World) NewEntities(count int, components ...any) []Entity {
	if count <= 0 {
		fail("World.NewEntities", errs.Newf("core", "World.NewEntities", "count must be positive, got %d", count))
	}

	components = createTransformComponents(components)
	if err := validateComponents(components); err != nil {
		fail("World.NewEntities", errs.Wrap("core", "World.NewEntities", err))
	}
	ids, err := w.archetypes.CreateBatch(count, componentTypes(components), components)
	if err != nil {
		fail("World.NewEntities", errs.Wrap("core", "World.NewEntities", err))
	}
	entities := make([]Entity, len(ids))
	for i, id := range ids {
		entities[i] = NewEntity(id)
	}
	return entities
}

// HasEntity reports whether entity identifies a live entity in the world.
func (w *World) HasEntity(entity Entity) bool {
	return w.archetypes.HasEntity(entity.id)
}

// DestroyEntity removes entity and all its components. It removes entity from
// its parent's children and detaches its live children, which remain in the
// world. A detached child's world transform is decomposed into a local
// [Transform], adding one if needed. Decomposition cannot preserve shear.
// To destroy descendants as well, use [World.DestroyTree] or [Commands.DestroyTree].
//
// DestroyEntity panics if entity is not live or destruction fails. Hierarchy
// changes made before a failure are not rolled back. Use [Commands.Destroy]
// to defer destruction until a flush.
func (w *World) DestroyEntity(entity Entity) {
	if p, ok := entity.Component[Parent](w); ok {
		removeChild(w, p.Entity, entity)
	}
	if children, ok := entity.Component[Children](w); ok {
		for _, child := range slices.Clone(children.Entities) {
			if w.HasEntity(child) {
				orphanChild(w, child)
			}
		}
	}
	res := w.archetypes.Destroy(entity.id)
	if res.Error != nil {
		fail("World.DestroyEntity", errs.Wrap("core", "World.DestroyEntity", res.Error))
	}
}

// DestroyEntities removes entities in order. If destruction fails, it panics;
// earlier entities remain destroyed and later entities are not attempted.
func (w *World) DestroyEntities(entities []Entity) {
	for _, entity := range entities {
		w.DestroyEntity(entity)
	}
}

// Must returns v if ok is true and panics if ok is false. Use it with lookups
// such as [World.Resource] and [Entity.Component] when absence is a
// programming error:
//
//	hub := core.Must(world.Resource[*signal.Hub]())
//
// Must does not check whether v is nil.
func Must[T any](v T, ok bool) T {
	if !ok {
		fail("Must", errs.Newf("core", "Must", "value of type %s is absent", reflect.TypeFor[T]()))
	}
	return v
}

func fail(call string, err error) {
	panic(errs.Wrap("core", call, err))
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

// ValidateComponents checks supplied component values for [World.NewEntity].
// It returns an error if a value is nil, is a pointer, or fails [Validatable]
// validation. It does not check generated components or whether entity IDs
// are available. Use it to report invalid runtime data before creating an
// entity.
func ValidateComponents(components ...any) error {
	return validateComponents(components)
}

// ValidateComponent checks a component value before it is added or set. It
// rejects pointers and calls [Validatable.Validate] on the value if it
// implements that interface. It does not reject a nil interface or check the
// entity, generated components, or pointer-receiver validation.
func ValidateComponent[T any](value T) error {
	var c any = value
	if err := validateComponentPointer(c); err != nil {
		return err
	}
	if v, ok := c.(Validatable); ok {
		return v.Validate()
	}
	return nil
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
