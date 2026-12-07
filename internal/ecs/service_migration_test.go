package ecs

import (
	"reflect"
	"slices"
	"testing"
)

func TestServiceAddComponents(t *testing.T) {
	svc := NewService()
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()

	mustCreateWithID(t, svc, 1, []reflect.Type{position}, []any{Position{X: 10, Y: 20}})

	result := svc.AddComponents(1, []reflect.Type{position}, []any{Position{X: 30, Y: 40}})
	if result.Error != nil {
		t.Fatalf("AddComponents failed: %v", result.Error)
	}
	if result.Moved {
		t.Error("Overwriting an existing component should not migrate")
	}

	pos, _ := svc.Component(1, position)
	if p, ok := pos.(Position); !ok || p.X != 30 || p.Y != 40 {
		t.Errorf("AddComponents didn't change position: %+v", pos)
	}

	result = svc.AddComponents(1, []reflect.Type{velocity}, []any{Velocity{X: 3, Y: 4}})
	if result.Error != nil {
		t.Fatalf("AddComponents migration failed: %v", result.Error)
	}
	if !result.Moved || result.MovedID != 1 {
		t.Errorf("Migration should report the target entity: %+v", result)
	}

	pos, _ = svc.Component(1, position)
	if p, ok := pos.(Position); !ok || p.X != 30 || p.Y != 40 {
		t.Errorf("Existing Position lost in migration: %+v", pos)
	}
	vel, _ := svc.Component(1, velocity)
	if v, ok := vel.(Velocity); !ok || v.X != 3 || v.Y != 4 {
		t.Errorf("New Velocity not set in migration: %+v", vel)
	}

	if svc.store.Len() != 1 {
		t.Errorf("Expected 1 archetype after migration, got %d", svc.store.Len())
	}

	mustCreateWithID(t, svc, 2, []reflect.Type{position, velocity}, []any{Position{X: 9}, Velocity{X: 9}})
	mustCreateWithID(t, svc, 3, []reflect.Type{position}, []any{Position{X: 7}})

	result = svc.AddComponents(3, []reflect.Type{velocity}, []any{Velocity{X: 5, Y: 6}})
	if result.Error != nil {
		t.Fatalf("AddComponents to pre-existing archetype failed: %v", result.Error)
	}
	if !result.Moved {
		t.Error("Expected migration to pre-existing archetype")
	}

	pos, _ = svc.Component(3, position)
	if p, ok := pos.(Position); !ok || p.X != 7 {
		t.Errorf("Position lost migrating to pre-existing archetype: %+v", pos)
	}

	result = svc.AddComponents(999, []reflect.Type{position}, []any{Position{X: 1}})
	if result.Error == nil {
		t.Error("AddComponents should fail for non-existent entity")
	}
}

func TestServiceRemoveComponents(t *testing.T) {
	svc := NewService()

	mustCreateWithID(t, svc, 1, []reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}, []any{
		Position{X: 10, Y: 20},
		Velocity{X: 3, Y: 4},
	})

	result := svc.RemoveComponents(1, []reflect.Type{reflect.TypeFor[Velocity]()})
	if result.Error != nil {
		t.Fatalf("RemoveComponents failed: %v", result.Error)
	}
	if !result.Moved || result.MovedID != 1 {
		t.Errorf("Migration should report the target entity: %+v", result)
	}

	if svc.HasComponent(1, reflect.TypeFor[Velocity]()) {
		t.Error("Velocity should be removed")
	}
	pos, _ := svc.Component(1, reflect.TypeFor[Position]())
	if p, ok := pos.(Position); !ok || p.X != 10 || p.Y != 20 {
		t.Errorf("Position lost in migration: %+v", pos)
	}

	result = svc.RemoveComponents(1, []reflect.Type{reflect.TypeFor[Health]()})
	if result.Error != nil {
		t.Fatalf("RemoveComponents no-op failed: %v", result.Error)
	}
	if result.Moved {
		t.Error("Removing an absent component should not migrate")
	}

	if result := svc.RemoveComponents(1, []reflect.Type{nil}); result.Error == nil {
		t.Error("RemoveComponents should fail for nil type")
	}

	result = svc.RemoveComponents(1, []reflect.Type{reflect.TypeFor[Position]()})
	if result.Error != nil {
		t.Fatalf("RemoveComponents failed: %v", result.Error)
	}
	if svc.HasComponent(1, reflect.TypeFor[Position]()) {
		t.Error("Position should be removed")
	}
	if _, ok := svc.Component(1, reflect.TypeFor[Position]()); ok {
		t.Error("Component should fail on empty archetype")
	}
	if result := svc.Destroy(1); result.Error != nil {
		t.Error("Bare entity should still be destroyable")
	}

	if result := svc.RemoveComponents(999, []reflect.Type{reflect.TypeFor[Position]()}); result.Error == nil {
		t.Error("RemoveComponents should fail for non-existent entity")
	}
}

func TestServiceRemoveComponentsPreservesValues(t *testing.T) {
	types := []reflect.Type{
		reflect.TypeFor[Health](),
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}
	tests := []struct {
		name      string
		remove    []reflect.Type
		wantMoved bool
	}{
		{name: "first", remove: types[:1], wantMoved: true},
		{name: "middle", remove: types[1:2], wantMoved: true},
		{name: "last", remove: types[2:], wantMoved: true},
		{name: "non-contiguous", remove: []reflect.Type{types[0], types[2]}, wantMoved: true},
		{name: "all", remove: types, wantMoved: true},
		{name: "absent", remove: []reflect.Type{reflect.TypeFor[struct{}]()}},
		{name: "empty"},
		{name: "present-and-absent", remove: []reflect.Type{types[0], reflect.TypeFor[struct{}]()}, wantMoved: true},
		{name: "duplicate", remove: []reflect.Type{types[0], types[0]}, wantMoved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService()
			values := [][]any{
				{Health{Value: 11}, Position{X: 12, Y: 13}, Velocity{X: 14, Y: 15}},
				{Health{Value: 21}, Position{X: 22, Y: 23}, Velocity{X: 24, Y: 25}},
				{Health{Value: 31}, Position{X: 32, Y: 33}, Velocity{X: 34, Y: 35}},
			}
			for i, row := range values {
				mustCreateWithID(t, svc, EntityID(i+1), types, row)
			}

			result := svc.RemoveComponents(1, tt.remove)
			if result.Error != nil {
				t.Fatalf("RemoveComponents: %v", result.Error)
			}
			if result.Moved != tt.wantMoved || (tt.wantMoved && result.MovedID != 1) {
				t.Errorf("RemoveComponents = %+v, want Moved=%v for entity 1", result, tt.wantMoved)
			}

			for i, row := range values {
				id := EntityID(i + 1)
				for j, typ := range types {
					wantPresent := id != 1 || !slices.Contains(tt.remove, typ)
					got, ok := svc.Component(id, typ)
					if ok != wantPresent || (wantPresent && !reflect.DeepEqual(got, row[j])) {
						t.Errorf("entity %d component %v = %v, %v; want %v, present=%v",
							id, typ, got, ok, row[j], wantPresent)
					}
					if got := svc.HasComponent(id, typ); got != wantPresent {
						t.Errorf("entity %d HasComponent(%v) = %v, want %v", id, typ, got, wantPresent)
					}
				}
			}
			if result := svc.Destroy(1); result.Error != nil {
				t.Errorf("Destroy migrated entity: %v", result.Error)
			}
		})
	}
}

func TestServiceMigrationSwapFixup(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()
	ops := []struct {
		name         string
		withVelocity bool
		run          func(*Service, EntityID) Result
	}{
		{"add", false, func(s *Service, id EntityID) Result {
			return s.AddComponents(id, []reflect.Type{velocity}, []any{Velocity{X: 0}})
		}},
		{"remove", true, func(s *Service, id EntityID) Result {
			return s.RemoveComponents(id, []reflect.Type{velocity})
		}},
	}
	for _, op := range ops {
		t.Run(op.name, func(t *testing.T) {
			svc := NewService()
			for i := 1; i <= 3; i++ {
				types := []reflect.Type{position}
				values := []any{Position{X: i}}
				if op.withVelocity {
					types = append(types, velocity)
					values = append(values, Velocity{X: i})
				}
				mustCreateWithID(t, svc, EntityID(i), types, values)
			}

			result := op.run(svc, 1)
			if result.Error != nil {
				t.Fatalf("operation failed: %v", result.Error)
			}
			if !result.Moved || result.MovedID != 1 {
				t.Fatalf("operation = %+v, want migration of entity 1", result)
			}

			pos, ok := svc.Component(3, position)
			if !ok {
				t.Fatalf("swapped entity 3 unreadable: %v", ok)
			}
			if p, ok := pos.(Position); !ok || p.X != 3 {
				t.Errorf("swapped entity 3 has wrong data: %+v", pos)
			}
		})
	}
}

func TestServiceStructuralChangesOnlyInvalidateArchetypeSet(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()
	tests := []struct {
		name string
		ids  [2]EntityID
		run  func(*Service, EntityID) Result
	}{
		{name: "destroy", ids: [2]EntityID{1, 2}, run: (*Service).Destroy},
		{name: "add", ids: [2]EntityID{1, 2}, run: func(s *Service, id EntityID) Result {
			return s.AddComponents(id, []reflect.Type{velocity}, []any{Velocity{X: 5}})
		}},
		{name: "remove", ids: [2]EntityID{3, 4}, run: func(s *Service, id EntityID) Result {
			return s.RemoveComponents(id, []reflect.Type{velocity})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService()
			for id := EntityID(1); id <= 4; id++ {
				types := []reflect.Type{position}
				values := []any{Position{X: int(id)}}
				if id >= 3 {
					types = append(types, velocity)
					values = append(values, Velocity{X: int(id)})
				}
				mustCreateWithID(t, svc, id, types, values)
			}
			loc, err := svc.location(tt.ids[0])
			if err != nil {
				t.Fatal(err)
			}
			sourceID := loc.ArchetypeID
			source, ok := svc.store.get(sourceID)
			if !ok {
				t.Fatalf("archetype %d not found", sourceID)
			}
			generation := svc.StoreGeneration()

			if result := tt.run(svc, tt.ids[0]); result.Error != nil {
				t.Fatalf("first operation: %v", result.Error)
			}
			if got := svc.StoreGeneration(); got != generation {
				t.Errorf("generation changed without an archetype change: got %d, want %d", got, generation)
			}
			if svc.store.Len() != 2 {
				t.Errorf("nonempty source should remain; got %d archetypes, want 2", svc.store.Len())
			}

			if result := tt.run(svc, tt.ids[1]); result.Error != nil {
				t.Fatalf("second operation: %v", result.Error)
			}
			if got := svc.StoreGeneration(); got != generation+1 {
				t.Errorf("deleting source generation = %d, want %d", got, generation+1)
			}
			if _, ok := svc.store.get(sourceID); ok {
				t.Error("empty source archetype was retained")
			}
			if _, ok := svc.store.byHash[source.Key().hash()]; ok {
				t.Error("empty source hash registration was retained")
			}
			if svc.store.Len() != 1 {
				t.Errorf("destination should remain; got %d archetypes, want 1", svc.store.Len())
			}
		})
	}
}
