package ecs

import (
	"reflect"
	"testing"
)

type Position struct{ X, Y int }
type Velocity struct{ X, Y int }
type Health struct{ Value int }

func TestStoreGetOrCreateVerifiesCollidingHash(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()

	s := newArchetypes()
	positionArchetype := s.getOrCreate(position)
	velocityHash := newKey(velocity).hash()
	s.byHash[velocityHash] = positionArchetype.ID()

	velocityArchetype := s.getOrCreate(velocity)
	if velocityArchetype == positionArchetype {
		t.Fatal("getOrCreate returned the wrong archetype for a colliding hash")
	}
	if !velocityArchetype.Key().equals(newKey(velocity)) {
		t.Fatalf("created archetype has key %v, want the velocity key", velocityArchetype.Key())
	}
	if got := newKey(position, velocity).Len(); got != 2 {
		t.Fatalf("key Len = %d, want 2", got)
	}
	if s.getOrCreate(velocity) != velocityArchetype {
		t.Fatal("repeat getOrCreate with a colliding key should resolve to the same archetype")
	}
}

func TestStoreGetOrCreateScansPastShadowedHash(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()

	s := newArchetypes()
	positionArchetype := s.getOrCreate(position)
	velocityArchetype := s.getOrCreate(velocity)
	s.byHash[newKey(position).hash()] = velocityArchetype.ID()

	if s.getOrCreate(position) != positionArchetype {
		t.Fatal("getOrCreate should scan past a shadowed hash registration")
	}
}

func TestStoreCleanupEmptyPreservesCollidingRegistration(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()

	s := newArchetypes()
	positionArchetype := s.getOrCreate(position)
	velocityArchetype := s.getOrCreate(velocity)
	velocityArchetype.insertEntity(1)
	positionHash := newKey(position).hash()
	s.byHash[positionHash] = velocityArchetype.ID()

	s.cleanupEmpty(positionArchetype)

	if _, ok := s.get(positionArchetype.ID()); ok {
		t.Error("empty archetype should have been removed")
	}
	if s.byHash[positionHash] != velocityArchetype.ID() {
		t.Error("cleanup must not unregister a hash slot naming another archetype")
	}
}

func TestStoreCleanupEmptyOnlyRemovesSource(t *testing.T) {
	s := newArchetypes()
	source := s.getOrCreate(reflect.TypeFor[Position]())
	other := s.getOrCreate(reflect.TypeFor[Velocity]())

	nonEmpty := s.getOrCreate(reflect.TypeFor[Health]())
	nonEmpty.insertEntity(1)
	generation := s.generation
	s.cleanupEmpty(nonEmpty)
	s.cleanupEmpty(nonEmpty)
	if _, ok := s.get(nonEmpty.ID()); !ok {
		t.Error("cleanupEmpty must not remove a non-empty archetype")
	}
	if s.generation != generation {
		t.Errorf("generation = %d after no-op cleanup, want %d", s.generation, generation)
	}

	s.cleanupEmpty(source)

	if _, ok := s.get(source.ID()); ok {
		t.Error("empty source archetype should be removed")
	}
	if _, ok := s.byHash[source.Key().hash()]; ok {
		t.Error("source hash registration should be removed")
	}
	if got, ok := s.get(other.ID()); !ok || got != other {
		t.Error("cleanup should not inspect or remove another empty archetype")
	}
	if s.byHash[other.Key().hash()] != other.ID() {
		t.Error("unrelated hash registration should remain")
	}
	if s.generation != generation+1 {
		t.Errorf("generation = %d, want %d", s.generation, generation+1)
	}
}

func TestArchetypeColumnAliasesStorage(t *testing.T) {
	position := reflect.TypeFor[Position]()
	a := newArchetype(1, newKey(position))
	index := a.insertEntity(7)
	a.setComponent(index, position, Position{X: 3})

	col := a.Column[Position]()
	if len(col) != 1 || col[index].X != 3 {
		t.Fatalf("column = %v, want the stored value", col)
	}
	col[index] = Position{X: 9}
	if c := a.component[Position](index); c == nil || c.X != 9 {
		t.Fatal("column must alias archetype storage without copying")
	}
}

func TestArchetypeEachEntity(t *testing.T) {
	position := reflect.TypeFor[Position]()
	a := newArchetype(1, newKey(position))
	a.insertEntity(3)
	a.insertEntity(5)
	a.insertEntity(7)

	var seen []EntityID
	a.EachEntity(func(index int, entityID EntityID) bool {
		if index != len(seen) {
			t.Fatalf("index = %d, want %d", index, len(seen))
		}
		seen = append(seen, entityID)
		return true
	})
	if len(seen) != 3 || seen[0] != 3 || seen[1] != 5 || seen[2] != 7 {
		t.Fatalf("eachEntity visited %v, want [3 5 7]", seen)
	}

	seen = seen[:0]
	a.EachEntity(func(index int, entityID EntityID) bool {
		seen = append(seen, entityID)
		return len(seen) < 2
	})
	if len(seen) != 2 {
		t.Fatalf("eachEntity should stop on a false yield, visited %v", seen)
	}
}

func TestComponentIDPanicsAtMaxTypes(t *testing.T) {
	type unregistered struct{}
	saved := nextComponentID
	nextComponentID = maxComponentTypes
	defer func() { nextComponentID = saved }()

	defer func() {
		if recover() == nil {
			t.Fatal("componentID should panic when maxComponentTypes is reached")
		}
	}()
	componentID(reflect.TypeFor[unregistered]())
}
