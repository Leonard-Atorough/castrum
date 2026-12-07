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

// World owns a game's entities, components, and registered resources.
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

	nextEntityID EntityID
	archetypes   *ecs.Service
}

// NewWorld creates an empty world.
func NewWorld() *World {
	return &World{
		entries:      make(map[reflect.Type]*resourceEntry[any]),
		eager:        make([]reflect.Type, 0, defaultEagerCapacity),
		nextEntityID: 1,
		archetypes:   ecs.NewService(),
	}
}

// NewEntity creates an entity with the given components and returns its
// handle. It returns an error if a component is nil, a pointer, or fails
// validation.
// Adding a [Transform] also adds its initial [PrevTransform] unless one is
// provided.
func (w *World) NewEntity(components ...any) (Entity, error) {
	components = createPreviousTransformComponents(components)

	if err := validateComponents(components); err != nil {
		return Entity{}, fmt.Errorf("castrum: NewEntity: %w", err)
	}
	id, err := w.getNextID()
	if err != nil {
		return Entity{}, err
	}
	entity := NewEntity(id)

	if err := w.archetypes.Create(entity.id, componentTypes(components), components); err != nil {
		return Entity{}, err
	}
	return entity, nil
}

// NewEntities creates count entities with the same components and returns
// their handles. Count must be positive. If creation fails, it returns
// the error and no handles, and creates no entities. Components must be
// non-nil, non-pointer values.
func (w *World) NewEntities(count int, components ...any) ([]Entity, error) {
	if count <= 0 {
		return nil, fmt.Errorf("castrum: NewEntities: count must be positive, got %d", count)
	}

	components = createPreviousTransformComponents(components)
	if err := validateComponents(components); err != nil {
		return nil, fmt.Errorf("castrum: NewEntities: %w", err)
	}
	if w.nextEntityID == 0 || uint64(count-1) > ^uint64(0)-uint64(w.nextEntityID) {
		return nil, fmt.Errorf("castrum: entity IDs exhausted")
	}
	types := componentTypes(components)
	entities := make([]Entity, count)
	ids := make([]EntityID, count)
	oldNext := w.nextEntityID
	for i := range entities {
		id := w.nextEntityID
		w.nextEntityID++
		entities[i] = NewEntity(id)
		ids[i] = id
	}

	if err := w.archetypes.CreateBatch(ids, types, components); err != nil {
		w.nextEntityID = oldNext
		return nil, err
	}
	return entities, nil
}

// HasEntity reports whether entity exists in the world.
func (w *World) HasEntity(entity Entity) bool {
	return w.archetypes.HasEntity(entity.id)
}

// DestroyEntity removes entity and its components from the world.
// It returns an error if entity does not exist.
func (w *World) DestroyEntity(entity Entity) error {
	res := w.archetypes.Destroy(entity.id)
	return res.Error
}

// DestroyEntities removes entities, stopping at the first error. Entities
// removed before an error remain destroyed.
func (w *World) DestroyEntities(entities []Entity) error {
	for _, entity := range entities {
		if err := w.DestroyEntity(entity); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) getNextID() (EntityID, error) {
	if w.nextEntityID == 0 {
		return 0, fmt.Errorf("castrum: entity IDs exhausted")
	}
	id := w.nextEntityID
	w.nextEntityID++
	return id, nil
}

func createPreviousTransformComponents(components []any) []any {
	var transform Transform
	hasTransform, hasPrev := false, false
	for _, c := range components {
		if t, ok := c.(Transform); ok {
			transform = t
			hasTransform = true
		}
		if _, ok := c.(PrevTransform); ok {
			hasPrev = true
		}
	}
	if hasTransform && !hasPrev {
		grown := make([]any, len(components), len(components)+1)
		copy(grown, components)
		return append(grown, transform.snapshot())
	}
	return components
}

func validateComponents(components []any) error {
	for i, c := range components {
		if c == nil {
			return fmt.Errorf("component at index %d is nil", i)
		}
		if err := validateComponentPointer(c); err != nil {
			return fmt.Errorf("component at index %d: %w", i, err)
		}
		if v, ok := c.(Validatable); ok {
			if err := v.Validate(); err != nil {
				return fmt.Errorf("component at index %d (%T): %w", i, c, err)
			}
		}
	}
	return nil
}

func validateComponentPointer(component any) error {
	if typ := reflect.TypeOf(component); typ != nil && typ.Kind() == reflect.Pointer {
		return fmt.Errorf("component %T is a pointer", component)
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
