package core

import (
	"fmt"
	"reflect"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

// EntityID identifies an entity in a [World]. Zero is reserved, and IDs are
// never reused during that world's lifetime.
type EntityID = ecs.EntityID

// Entity is a comparable handle to an entity in a [World]. The zero value and
// handles to destroyed entities do not identify a live entity; use
// [World.HasEntity] to check.
//
// A handle does not encode world identity. Use it only with the world that
// created its entity; another world may have an entity with the same ID.
type Entity struct {
	id EntityID
}

// NewEntity constructs a handle for id without checking whether the entity
// exists. Use [World.NewEntity] to create an entity.
func NewEntity(id EntityID) Entity {
	return Entity{id: id}
}

// ID returns the entity's identifier.
func (e Entity) ID() EntityID {
	return e.id
}

// Component returns the entity's component of type T. It reports false if the
// entity does not exist or does not have T.
func (e Entity) Component[T any](w *World) (T, bool) {
	return w.archetypes.ComponentAs[T](e.id)
}

// ChangedOn returns the ticks when T was added and most recently changed.
// Compare them with [World.Tick]. It reports ok=false if the entity does not
// exist, does not have T, or T does not implement [TrackChanges].
func (e Entity) ChangedOn[T any](w *World) (added, changed uint64, ok bool) {
	return w.archetypes.Ticks(e.id, reflect.TypeFor[T]())
}

// HasComponent reports whether the entity exists and has a component of type T.
func (e Entity) HasComponent[T any](w *World) bool {
	return w.archetypes.HasComponent(e.id, reflect.TypeFor[T]())
}

// SetComponent replaces the entity's component of type T, which must already
// be present. It returns an error if the entity or component does not exist,
// value is a pointer, or value fails validation.
func (e Entity) SetComponent[T any](w *World, value T) error {
	if err := validateComponentPointer(value); err != nil {
		return fmt.Errorf("castrum: SetComponent: %w", err)
	}
	return w.archetypes.SetComponent(e.id, reflect.TypeFor[T](), value)
}

// Update passes a copy of the entity's component of type T to fn, then writes
// the result back. It returns an error if the entity or component does not
// exist, or if the updated value fails the validation performed by
// [Entity.SetComponent].
func (e Entity) Update[T any](w *World, fn func(*T)) error {
	value, ok := e.Component[T](w)
	if !ok {
		return fmt.Errorf("castrum: entity %d has no component %v", e.id, reflect.TypeFor[T]())
	}
	fn(&value)
	return e.SetComponent(w, value)
}

// AddComponent adds or replaces the entity's component of type T. Other
// components are preserved. Adding a [Transform] also adds [WorldTransform]
// and [PrevTransform] if they are missing. It returns an error if value is a
// pointer or fails validation.
func (e Entity) AddComponent[T any](w *World, value T) error {
	if err := validateComponentPointer(value); err != nil {
		return fmt.Errorf("castrum: AddComponent: %w", err)
	}
	expanded := createTransformComponents([]any{value})
	types := make([]reflect.Type, 0, len(expanded))
	values := make([]any, 0, len(expanded))
	for _, v := range expanded {
		switch v.(type) {
		case WorldTransform:
			if e.HasComponent[WorldTransform](w) {
				continue
			}
		case PrevTransform:
			if e.HasComponent[PrevTransform](w) {
				continue
			}
		}
		types = append(types, reflect.TypeOf(v))
		values = append(values, v)
	}
	return w.archetypes.AddComponents(e.id, types, values).Error
}

// RemoveComponent removes the entity's component of type T. Other components
// remain unchanged. Removing a component the entity does not have succeeds
// without effect; it returns an error if the entity does not exist.
func (e Entity) RemoveComponent[T any](w *World) error {
	types := []reflect.Type{reflect.TypeFor[T]()}
	if reflect.TypeFor[T]() == reflect.TypeFor[Transform]() {
		types = append(types, reflect.TypeFor[PrevTransform](), reflect.TypeFor[WorldTransform]())
	}
	return w.archetypes.RemoveComponents(e.id, types).Error

}
