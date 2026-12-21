package core

import (
	"fmt"
	"reflect"

	"github.com/Leonard-Atorough/castrum/errs"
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

// MustComponent returns the entity's component of type T, panicking if the
// entity does not exist or does not have T. Use it only for components
// guaranteed by construction; use [Entity.Component] when the component may
// be absent.
func (e Entity) MustComponent[T any](w *World) T {
	value, ok := e.Component[T](w)
	if !ok {
		panic(fmt.Sprintf("castrum: MustComponent[%s]: entity %d does not have the component", reflect.TypeFor[T](), e.id))
	}
	return value
}

// ChangedOn returns the ticks when T was added and most recently changed.
// Compare them with [World.Tick]. It reports ok=false if the entity does not
// exist, does not have T, or T does not implement [TrackChanges].
func (e Entity) ChangedOn[T any](w *World) (added, changed uint64, ok bool) {
	return w.archetypes.Ticks(e.id, reflect.TypeFor[T]())
}

// HasComponent reports whether the entity exists and has a component of type T.
func (e Entity) HasComponent[T any](w *World) bool {
	return w.archetypes.HasComponent[T](e.id)
}

// SetComponent replaces the entity's component of type T, which must already
// be present. It panics if the entity or component does not exist, T is a
// pointer type, or value fails validation; use [Entity.TrySetComponent] to
// handle those cases. A validation failure leaves the stored component
// unchanged.
//
// The write is allocation-free: the value lands in the typed column directly.
func (e Entity) SetComponent[T any](w *World, value T) {
	must("Entity.SetComponent", e, e.TrySetComponent(w, value))
}

// TrySetComponent is [Entity.SetComponent] with an error return instead of a
// panic.
func (e Entity) TrySetComponent[T any](w *World, value T) error {
	if reflect.TypeFor[T]().Kind() == reflect.Pointer {
		return errs.Newf("core", "Entity.TrySetComponent", "component %v is a pointer", reflect.TypeFor[T]())
	}
	return errs.Wrap("core", "Entity.TrySetComponent", w.archetypes.SetComponent(e.id, value))
}

// Update applies fn to the entity's stored component of type T in place, then
// validates and stamps it. It panics if the entity or component does not exist,
// or if the component fn leaves behind fails validation; use
// [Entity.TryUpdate] to handle those cases. A validation failure restores the
// previous value.
//
// fn mutates the component directly: the pointer is valid only for fn's
// duration and must not be retained, like a typed query row; a panicking fn
// leaves its mutations behind. The write is allocation-free.
func (e Entity) Update[T any](w *World, fn func(*T)) {
	must("Entity.Update", e, e.TryUpdate(w, fn))
}

// TryUpdate is [Entity.Update] with an error return instead of a panic.
func (e Entity) TryUpdate[T any](w *World, fn func(*T)) error {
	if reflect.TypeFor[T]().Kind() == reflect.Pointer {
		return errs.Newf("core", "Entity.TryUpdate", "component %v is a pointer", reflect.TypeFor[T]())
	}
	if err := w.archetypes.UpdateT(e.id, fn); err != nil {
		return errs.Wrapf("core", "Entity.TryUpdate", err, "entity %d", e.id)
	}
	return nil
}

// AddComponent adds or replaces the entity's component of type T. Other
// components are preserved. Adding a [Transform] also adds [WorldTransform]
// and [PrevTransform] if they are missing. It panics if value is a pointer
// or fails validation, or the entity does not exist; use
// [Entity.TryAddComponent] to handle those cases.
func (e Entity) AddComponent[T any](w *World, value T) {
	must("Entity.AddComponent", e, e.TryAddComponent(w, value))
}

// TryAddComponent is [Entity.AddComponent] with an error return instead of a
// panic.
func (e Entity) TryAddComponent[T any](w *World, value T) error {
	if err := validateComponentPointer(value); err != nil {
		return errs.Wrap("core", "Entity.TryAddComponent", err)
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
	return errs.Wrap("core", "Entity.TryAddComponent", w.archetypes.AddComponents(e.id, types, values).Error)
}

// RemoveComponent removes the entity's component of type T. Other components
// remain unchanged. Removing a component the entity does not have succeeds
// without effect; it panics if the entity does not exist — use
// [Entity.TryRemoveComponent] to handle that case.
func (e Entity) RemoveComponent[T any](w *World) {
	must("Entity.RemoveComponent", e, e.TryRemoveComponent[T](w))
}

// TryRemoveComponent is [Entity.RemoveComponent] with an error return instead
// of a panic.
func (e Entity) TryRemoveComponent[T any](w *World) error {
	types := []reflect.Type{reflect.TypeFor[T]()}
	if reflect.TypeFor[T]() == reflect.TypeFor[Transform]() {
		types = append(types, reflect.TypeFor[PrevTransform](), reflect.TypeFor[WorldTransform]())
	}
	return errs.Wrap("core", "Entity.TryRemoveComponent", w.archetypes.RemoveComponents(e.id, types).Error)

}
