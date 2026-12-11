// Package core provides [World]-owned entities and resources, [Query]
// iteration over components, and the [System] and [Context] contracts for
// updating a game.
package core

import (
	"fmt"
	"reflect"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

const defaultEagerCapacity = 8

// World owns a game's entities, components, and resources.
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
// [PrevTransform]; the previous transform is initialized from the world
// transform.
func (w *World) NewEntity(components ...any) (Entity, error) {
	components = createTransformComponents(components)

	if err := validateComponents(components); err != nil {
		return Entity{}, fmt.Errorf("castrum: core: World.NewEntity: %w", err)
	}
	id, err := w.archetypes.Create(componentTypes(components), components)
	if err != nil {
		return Entity{}, err
	}
	return NewEntity(id), nil
}

// NewEntities creates count entities with the same components and returns
// their handles. Count must be positive. Components must be non-nil,
// non-pointer values that pass validation. If creation fails, it returns an
// error and no handles, and creates no entities. Transform handling matches
// [World.NewEntity].
func (w *World) NewEntities(count int, components ...any) ([]Entity, error) {
	if count <= 0 {
		return nil, fmt.Errorf("castrum: core: World.NewEntities: count must be positive, got %d", count)
	}

	components = createTransformComponents(components)
	if err := validateComponents(components); err != nil {
		return nil, fmt.Errorf("castrum: core: World.NewEntities: %w", err)
	}
	ids, err := w.archetypes.CreateBatch(count, componentTypes(components), components)
	if err != nil {
		return nil, err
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

// DestroyEntity removes entity and all its components. It returns an error if
// entity does not identify a live entity in the world.
func (w *World) DestroyEntity(entity Entity) error {
	res := w.archetypes.Destroy(entity.id)
	return res.Error
}

// DestroyEntities removes entities in order, stopping at the first error.
// Entities removed before an error remain destroyed; later entities are
// unchanged.
func (w *World) DestroyEntities(entities []Entity) error {
	for _, entity := range entities {
		if err := w.DestroyEntity(entity); err != nil {
			return err
		}
	}
	return nil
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
		grown = append(grown, world.snapshot())
	}
	return grown
}

func validateComponents(components []any) error {
	for i, c := range components {
		if c == nil {
			return fmt.Errorf("castrum: core: validateComponents: component at index %d is nil", i)
		}
		if err := validateComponentPointer(c); err != nil {
			return fmt.Errorf("castrum: core: validateComponents: component at index %d: %w", i, err)
		}
		if v, ok := c.(Validatable); ok {
			if err := v.Validate(); err != nil {
				return fmt.Errorf("castrum: core: validateComponents: component at index %d (%T): %w", i, c, err)
			}
		}
	}
	return nil
}

func validateComponentPointer(component any) error {
	if typ := reflect.TypeOf(component); typ != nil && typ.Kind() == reflect.Pointer {
		return fmt.Errorf("castrum: core: validateComponentPointer: component %T is a pointer", component)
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
