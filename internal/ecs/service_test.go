package ecs

import (
	"reflect"
	"slices"
	"testing"
)

func mustCreateWithID(t *testing.T, svc *Service, id EntityID, types []reflect.Type, values []any) {
	t.Helper()
	if err := svc.createWithID(id, types, values); err != nil {
		t.Fatalf("createWithID(%d): %v", id, err)
	}
}

func aliveCount(s *Service) int {
	n := 0
	for _, a := range s.alive {
		if a {
			n++
		}
	}
	return n
}

func TestServiceCreateAndComponent(t *testing.T) {
	svc := NewService()

	mustCreateWithID(t, svc, 1, []reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}, []any{
		Position{X: 10, Y: 20},
		Velocity{X: 1, Y: 2},
	})

	pos, ok := svc.Component(1, reflect.TypeFor[Position]())
	if !ok {
		t.Fatalf("Component failed: %v", ok)
	}
	if p, ok := pos.(Position); !ok || p.X != 10 || p.Y != 20 {
		t.Errorf("Got wrong position: %+v", pos)
	}

	if !svc.HasComponent(1, reflect.TypeFor[Position]()) {
		t.Error("HasComponent should return true for existing component")
	}
	if svc.HasComponent(1, reflect.TypeFor[Health]()) {
		t.Error("HasComponent should return false for non-existent component")
	}
	if svc.HasComponent(999, reflect.TypeFor[Position]()) {
		t.Error("HasComponent should return false for non-existent entity")
	}
}

func TestServiceCreateBatch(t *testing.T) {
	svc := NewService()
	types := []reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}
	initialValues := []any{Position{X: 1}, Velocity{X: 2}}
	mustCreateWithID(t, svc, 10, types, initialValues)

	values := []any{Position{X: 3, Y: 4}, Velocity{X: 5, Y: 6}}
	ids, err := svc.CreateBatch(3, types, values)
	if err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}
	if !slices.Equal(ids, []EntityID{1, 2, 3}) {
		t.Fatalf("CreateBatch ids = %v, want freshly minted [1 2 3]", ids)
	}

	for _, id := range ids {
		position, ok := svc.Component(id, reflect.TypeFor[Position]())
		if !ok || position != values[0] {
			t.Errorf("entity %d Position = %v, ok %t; want %v", id, position, ok, values[0])
		}
		velocity, ok := svc.Component(id, reflect.TypeFor[Velocity]())
		if !ok || velocity != values[1] {
			t.Errorf("entity %d Velocity = %v, ok %t; want %v", id, velocity, ok, values[1])
		}
	}

	position, ok := svc.Component(10, reflect.TypeFor[Position]())
	if !ok || position != initialValues[0] {
		t.Errorf("existing entity Position = %v, ok %t; want %v", position, ok, initialValues[0])
	}
}

func TestServiceCreateWithIDRejectsExisting(t *testing.T) {
	svc := NewService()
	typ := reflect.TypeFor[Position]()
	mustCreateWithID(t, svc, 2, []reflect.Type{typ}, []any{Position{X: 1}})

	if err := svc.createWithID(2, []reflect.Type{typ}, []any{Position{X: 9}}); err == nil {
		t.Fatal("createWithID with an existing ID should fail")
	}
	position, ok := svc.Component(2, typ)
	if !ok || position != (Position{X: 1}) {
		t.Errorf("existing entity component = %v, ok %t; want unchanged Position{X: 1}", position, ok)
	}
}

func TestServiceCreateBatchExhaustionLeavesNoMutation(t *testing.T) {
	svc := NewService()
	typ := reflect.TypeFor[Position]()
	mustCreateWithID(t, svc, 2, []reflect.Type{typ}, []any{Position{X: 1}})
	location, err := svc.location(2)
	if err != nil {
		t.Fatal(err)
	}
	generation := svc.store.generation
	svc.nextID = ^EntityID(0)

	if _, err := svc.CreateBatch(2, []reflect.Type{typ}, []any{Position{X: 9}}); err == nil {
		t.Fatal("CreateBatch spanning ID exhaustion should fail")
	}
	if svc.nextID != ^EntityID(0) {
		t.Errorf("nextID changed after rejection: %d", svc.nextID)
	}
	if aliveCount(svc) != 1 {
		t.Errorf("alive count changed after rejection: %d", aliveCount(svc))
	}
	if gotLoc, err := svc.location(2); err != nil || gotLoc != location {
		t.Errorf("location after rejection = %v, %v; want %v", gotLoc, err, location)
	}
	if svc.store.Len() != 1 || svc.store.generation != generation {
		t.Error("archetype store changed after rejection")
	}
	value, ok := svc.Component(2, typ)
	if !ok || value != (Position{X: 1}) {
		t.Errorf("existing component changed: %v, %t", value, ok)
	}
}

func TestServiceIDsDoNotWrap(t *testing.T) {
	svc := NewService()
	svc.nextID = ^EntityID(0)
	if _, err := svc.CreateBatch(2, nil, nil); err == nil {
		t.Fatal("batch spanning ID exhaustion must fail")
	}
	svc.nextID = 0
	if _, err := svc.Create(nil, nil); err == nil {
		t.Fatal("spawn after exhaustion must fail")
	}
	if svc.HasEntity(0) {
		t.Fatal("zero entity ID must never be alive")
	}
}

func TestServiceDestroyClearsColumnTail(t *testing.T) {
	type payload struct{ data []byte }
	for _, tc := range []struct {
		name  string
		count int
		id    EntityID
	}{
		{"only row", 1, 1},
		{"last row", 3, 3},
		{"swap removal", 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService()
			types := []reflect.Type{reflect.TypeFor[Position](), reflect.TypeFor[payload]()}
			for i := 1; i <= tc.count; i++ {
				mustCreateWithID(t, svc, EntityID(i), types, []any{Position{X: i}, payload{[]byte{byte(i)}}})
			}
			loc, err := svc.location(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			arch, ok := svc.store.get(loc.ArchetypeID)
			if !ok {
				t.Fatalf("archetype %d not found", loc.ArchetypeID)
			}
			result := svc.Destroy(tc.id)
			if result.Error != nil {
				t.Fatal(result.Error)
			}
			if svc.HasEntity(tc.id) {
				t.Fatal("destroyed entity still reported alive")
			}
			for _, typ := range types {
				col := arch.columnFor(typ)
				if col.len != tc.count-1 {
					t.Fatalf("column %v length = %d, want %d", typ, col.len, tc.count-1)
				}
				for i, b := range tailBytes(col) {
					if b != 0 {
						t.Fatalf("%v tail byte %d = %d, want 0 (tail must stay zeroed)", typ, i, b)
					}
				}
			}
			for i := 1; i <= tc.count; i++ {
				if EntityID(i) == tc.id {
					continue
				}
				position, ok := svc.Component(EntityID(i), types[0])
				if !ok || position != (Position{X: i}) {
					t.Errorf("survivor %d position = %v, %t", i, position, ok)
				}
				value, ok := svc.Component(EntityID(i), types[1])
				p, isPayload := value.(payload)
				if !ok || !isPayload || !slices.Equal(p.data, []byte{byte(i)}) {
					t.Errorf("survivor %d payload = %v, %t", i, value, ok)
				}
			}
		})
	}
}

func TestServiceDestroyIsIdempotentError(t *testing.T) {
	svc := NewService()
	mustCreateWithID(t, svc, 1, []reflect.Type{reflect.TypeFor[Position]()}, []any{Position{X: 1}})
	if res := svc.Destroy(1); res.Error != nil {
		t.Fatal(res.Error)
	}
	if res := svc.Destroy(1); res.Error == nil {
		t.Fatal("second Destroy of the same entity should fail")
	}
	if svc.HasEntity(1) {
		t.Fatal("entity still alive after Destroy")
	}
}

func TestServiceMatch(t *testing.T) {
	svc := NewService()

	mustCreateWithID(t, svc, 1, []reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}, []any{Position{X: 1}, Velocity{X: 1}})

	mustCreateWithID(t, svc, 2, []reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Health](),
	}, []any{Position{X: 2}, Health{Value: 100}})

	mustCreateWithID(t, svc, 3, []reflect.Type{
		reflect.TypeFor[Position](),
	}, []any{Position{X: 3}})

	archetypes := svc.Match(
		[]reflect.Type{reflect.TypeFor[Position]()},
		[]reflect.Type{},
	)
	if len(archetypes) != 3 {
		t.Errorf("Expected 3 archetypes with Position, got %d", len(archetypes))
	}

	archetypes = svc.Match(
		[]reflect.Type{reflect.TypeFor[Position]()},
		[]reflect.Type{reflect.TypeFor[Velocity]()},
	)
	if len(archetypes) != 2 {
		t.Errorf("Expected 2 archetypes with Position but not Velocity, got %d", len(archetypes))
	}
}

func TestServiceMatchWithUnregisteredTypeReturnsEmpty(t *testing.T) {
	svc := NewService()
	mustCreateWithID(t, svc, 1, []reflect.Type{reflect.TypeFor[Position]()}, []any{Position{X: 1}})

	if got := svc.Match([]reflect.Type{reflect.TypeFor[Health]()}, nil); len(got) != 0 {
		t.Fatalf("Match with a type no archetype has = %d archetypes, want 0", len(got))
	}
}

func TestServiceSetComponent(t *testing.T) {
	svc := NewService()

	mustCreateWithID(t, svc, 1, []reflect.Type{
		reflect.TypeFor[Position](),
	}, []any{Position{X: 10, Y: 20}})

	err := svc.SetComponent(1, reflect.TypeFor[Position](), Position{X: 30, Y: 40})
	if err != nil {
		t.Fatalf("SetComponent failed: %v", err)
	}

	pos, _ := svc.Component(1, reflect.TypeFor[Position]())
	if p, ok := pos.(Position); !ok || p.X != 30 || p.Y != 40 {
		t.Errorf("SetComponent didn't update: %+v", pos)
	}

	err = svc.SetComponent(1, reflect.TypeFor[Velocity](), Velocity{X: 1, Y: 1})
	if err == nil {
		t.Error("SetComponent should fail for non-existent component type")
	}
}

func TestServiceErrorCases(t *testing.T) {
	svc := NewService()

	_, err := svc.Create([]reflect.Type{
		reflect.TypeFor[Position](),
		reflect.TypeFor[Velocity](),
	}, []any{
		Position{X: 1},
	})
	if err == nil {
		t.Error("Create should fail with mismatched types/values")
	}

	if result := svc.Destroy(999); result.Error == nil {
		t.Error("Remove should fail for non-existent entity")
	}
}

func TestServiceMatchIntoReusesCapacity(t *testing.T) {
	position := reflect.TypeFor[Position]()
	velocity := reflect.TypeFor[Velocity]()
	health := reflect.TypeFor[Health]()

	svc := NewService()
	mustCreateWithID(t, svc, 1, []reflect.Type{position}, []any{Position{}})
	mustCreateWithID(t, svc, 2, []reflect.Type{position, velocity}, []any{Position{}, Velocity{}})

	buf := svc.MatchInto(nil, []reflect.Type{position}, nil)
	if len(buf) != 2 {
		t.Fatalf("MatchInto found %d matches, want 2", len(buf))
	}
	first := &buf[0]

	buf = svc.MatchInto(buf, []reflect.Type{position}, nil)
	if len(buf) != 2 {
		t.Fatalf("MatchInto found %d matches on reuse, want 2", len(buf))
	}
	if &buf[0] != first {
		t.Fatal("MatchInto must reuse the buffer's backing array when capacity fits")
	}

	buf = svc.MatchInto(buf, []reflect.Type{position, health}, nil)
	if len(buf) != 0 {
		t.Fatalf("MatchInto found %d matches, want 0", len(buf))
	}

	if got := svc.Match([]reflect.Type{position}, nil); len(got) != 2 {
		t.Fatalf("Match found %d matches, want 2", len(got))
	}
}
