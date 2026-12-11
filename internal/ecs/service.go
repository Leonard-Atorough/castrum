package ecs

import (
	"fmt"
	"reflect"
	"unsafe"
)

const initialLocationCapacity = 16

// Location identifies an entity's row in an archetype.
type Location struct {
	// ArchetypeID identifies the archetype containing the entity.
	ArchetypeID archetypeID
	// Index is the entity's row within that archetype.
	Index int
}

// Result describes the outcome of an entity operation.
type Result struct {
	// Moved reports whether an entity moved within or between archetypes.
	Moved bool
	// MovedID identifies the moved entity when Moved is true.
	MovedID EntityID
	// Error is the failure encountered by the operation, if any.
	Error error
}

// Removal records the removal of a tracked component type from an entity.
type Removal struct {
	// Entity identifies the entity that lost the component.
	Entity EntityID
	// Tick is the change tick at which the removal was recorded.
	Tick uint64
}

// Service manages entities, their component values, and archetype locations.
// It allocates entity IDs starting at 1.
type Service struct {
	store *store
	// locations and alive are indexed by entity ID - 1.
	locations []Location
	alive     []bool
	// nextID is the next entity ID to mint. Zero means exhausted.
	nextID       EntityID
	tick         uint64
	generation   uint64
	removals     map[reflect.Type][]Removal
	prevRemovals map[reflect.Type][]Removal
}

// NewService returns an empty entity service.
func NewService() *Service {
	return &Service{
		store:     newArchetypes(),
		locations: make([]Location, 0, initialLocationCapacity),
		alive:     make([]bool, 0, initialLocationCapacity),
		nextID:    1,
	}
}

// Tick returns the current change tick.
func (s *Service) Tick() uint64 {
	return s.tick
}

// ServiceGeneration returns a version that changes on entity creation,
// destruction, or archetype migration. Component value writes do not change
// it. Snapshot it and compare later to detect that stored row indices may have
// moved.
func (s *Service) ServiceGeneration() uint64 {
	return s.generation
}

// AdvanceTick advances the change tick by one. Removal records from the
// previous tick remain readable until the next advance.
func (s *Service) AdvanceTick() {
	s.tick++
	s.prevRemovals, s.removals = s.removals, s.prevRemovals
	clear(s.removals)
}

// Removals returns the removal records for typ from the current and the
// previous tick window, oldest first. The result is newly allocated, or nil
// when the type is untracked or nothing was removed in either window.
func (s *Service) Removals(typ reflect.Type) []Removal {
	prev := s.prevRemovals[typ]
	cur := s.removals[typ]
	if len(prev) == 0 && len(cur) == 0 {
		return nil
	}
	out := make([]Removal, 0, len(prev)+len(cur))
	out = append(out, prev...)
	out = append(out, cur...)
	return out
}

func (s *Service) logRemoval(typ reflect.Type, entityID EntityID) {
	if !isTracked(typ) {
		return
	}
	if s.removals == nil {
		s.removals = make(map[reflect.Type][]Removal)
	}
	s.removals[typ] = append(s.removals[typ], Removal{Entity: entityID, Tick: s.tick})
}

// HasEntity reports whether entityID exists in the service.
func (s *Service) HasEntity(entityID EntityID) bool {
	return entityID > 0 && entityID <= EntityID(len(s.alive)) && s.alive[entityID-1]
}

// Create mints a fresh entity ID and adds an entity with the given component
// types and values. Types and values must have the same length. Each value
// must be assignable to its corresponding type and pass validation. It returns
// an error if IDs are exhausted or validation fails.
func (s *Service) Create(types []reflect.Type, values []any) (EntityID, error) {
	if err := validateComponentInput(types, values); err != nil {
		return 0, err
	}
	for _, value := range values {
		if err := validateComponent(value); err != nil {
			return 0, err
		}
	}
	if s.nextID == 0 {
		return 0, fmt.Errorf("castrum: ecs: Service.Create: entity IDs exhausted")
	}
	id := s.nextID
	if err := s.createWithID(id, types, values); err != nil {
		return 0, err
	}
	s.nextID++
	return id, nil
}

func (s *Service) createWithID(entityID EntityID, types []reflect.Type, values []any) error {
	if s.HasEntity(entityID) {
		return fmt.Errorf("castrum: ecs: Service.createWithID: entity with ID %d already exists", entityID)
	}

	arch := s.store.getOrCreate(types...)
	index := arch.insertEntity(entityID)
	for i, t := range types {
		arch.setComponent(index, t, values[i])
		arch.stampAdded(t, index, s.tick)
	}
	s.setLocation(entityID, Location{
		ArchetypeID: arch.ID(),
		Index:       index,
	})
	s.generation++
	return nil
}

// CreateBatch mints count fresh entity IDs and adds an entity for each with the
// same component types and values. The same validation rules as [Service.Create]
// apply. It returns an error if count is not positive, IDs are exhausted, or
// validation fails. On error no entities are created.
func (s *Service) CreateBatch(count int, types []reflect.Type, values []any) ([]EntityID, error) {
	if count <= 0 {
		return nil, fmt.Errorf("castrum: ecs: Service.CreateBatch: count must be positive")
	}
	if err := validateComponentInput(types, values); err != nil {
		return nil, err
	}
	for _, value := range values {
		if err := validateComponent(value); err != nil {
			return nil, err
		}
	}
	if s.nextID == 0 || uint64(count-1) > ^uint64(0)-uint64(s.nextID) {
		return nil, fmt.Errorf("castrum: ecs: Service.CreateBatch: entity IDs exhausted")
	}

	ids := make([]EntityID, count)
	for i := range ids {
		ids[i] = s.nextID
		s.nextID++
	}

	arch := s.store.getOrCreate(types...)
	start := arch.insertEntities(ids)
	end := start + len(ids)
	for j, t := range types {
		col := arch.columnFor(t)
		v := reflect.New(t).Elem()
		v.Set(reflect.ValueOf(values[j]))
		src := unsafe.Pointer(uintptr(v.Addr().UnsafePointer()))
		for i := start; i < end; i++ {
			col.set(i, src)
		}
		arch.stampAddedRange(t, start, end, s.tick)
	}
	for i, id := range ids {
		s.setLocation(id, Location{
			ArchetypeID: arch.ID(),
			Index:       start + i,
		})
	}
	s.generation++
	return ids, nil
}

// Destroy removes an entity and its components. If removing its row moves
// another entity within the archetype, the result identifies that entity in
// [Result.MovedID]. Destroy reports an error in [Result.Error] if entityID
// does not exist. Tracked component removals are recorded in [Service.Removals].
func (s *Service) Destroy(entityID EntityID) Result {
	loc, err := s.location(entityID)
	if err != nil {
		return Result{
			Error: err,
		}
	}

	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return Result{
			Error: fmt.Errorf("castrum: ecs: Service.Destroy: archetype with ID %d not found", loc.ArchetypeID),
		}
	}

	arch.key.each(func(t ComponentID) {
		s.logRemoval(componentIdTypes[t], entityID)
	})
	movedID, moved := arch.removeEntity(loc.Index)
	s.clearLocation(entityID)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}
	s.generation++
	s.store.cleanupEmpty(arch)

	return Result{
		Moved:   moved,
		MovedID: movedID,
	}
}

// AddComponents attaches or replaces components on an existing entity.
// Existing values for unspecified types are preserved. If all specified types
// are already present, their values are replaced without migration. Component
// values must be assignable to their corresponding types and pass validation.
// Invalid input leaves the entity unchanged.
//
// The result reports errors in [Result.Error]. [Result.Moved] and
// [Result.MovedID] identify the target entity when it migrates. They do not
// report any other entity moved by swap-removal.
func (s *Service) AddComponents(entityID EntityID, types []reflect.Type, values []any) Result {
	if err := validateComponentInput(types, values); err != nil {
		return Result{
			Error: err,
		}
	}
	// Validate before any mutation so a failure leaves the entity in its
	// current archetype, untouched.
	for _, value := range values {
		if err := validateComponent(value); err != nil {
			return Result{
				Error: err,
			}
		}
	}

	loc, err := s.location(entityID)
	if err != nil {
		return Result{
			Error: err,
		}
	}

	from, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return Result{
			Error: fmt.Errorf("castrum: ecs: Service.AddComponents: archetype with ID %d not found", loc.ArchetypeID),
		}
	}

	if from.key.containsAll(types...) {
		for i, t := range types {
			from.setComponent(loc.Index, t, values[i])
			from.StampChanged(t, loc.Index, s.tick)
		}
		return Result{}
	}

	oldKey := from.key
	oldValues := make([]any, oldKey.Len())
	// Ticks are snapshotted only when the archetype tracks anything, so
	// untracked migrations allocate nothing extra.
	var oldTicks []tickPair
	if from.trackedCount() > 0 {
		oldTicks = make([]tickPair, oldKey.Len())
	}
	i := 0
	oldKey.each(func(id ComponentID) {
		t := componentIdTypes[id]
		oldValues[i] = from.componentAny(loc.Index, t)
		if oldTicks != nil {
			oldTicks[i] = from.tickPairAt(t, loc.Index)
		}
		i++
	})

	movedID, moved := from.removeEntity(loc.Index)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}

	to := s.store.getOrCreate(append(keyTypes(oldKey), types...)...)
	newIndex := to.insertEntity(entityID)
	i = 0
	oldKey.each(func(id ComponentID) {
		t := componentIdTypes[id]
		to.setComponent(newIndex, t, oldValues[i])
		if oldTicks != nil {
			to.setTicks(t, newIndex, oldTicks[i])
		}
		i++
	})
	for i, t := range types {
		to.setComponent(newIndex, t, values[i])
		if oldKey.contains(t) {
			to.StampChanged(t, newIndex, s.tick)
		} else {
			to.stampAdded(t, newIndex, s.tick)
		}
	}
	s.setLocation(entityID, Location{
		ArchetypeID: to.ID(),
		Index:       newIndex,
	})
	s.generation++

	s.store.cleanupEmpty(from)

	return Result{
		Moved:   true,
		MovedID: entityID,
	}
}

// RemoveComponents detaches the specified component types from an existing
// entity. Types the entity does not have are ignored. Remaining values are
// preserved when the entity migrates.
// Removing all components leaves the entity in an empty archetype. Tracked
// component removals are recorded in [Service.Removals].
//
// The result reports errors in [Result.Error]. [Result.Moved] and
// [Result.MovedID] identify the target entity when it migrates. They do not
// report any other entity moved by swap-removal.
func (s *Service) RemoveComponents(entityID EntityID, types []reflect.Type) Result {
	if err := validateTypes(types); err != nil {
		return Result{
			Error: err,
		}
	}

	loc, err := s.location(entityID)
	if err != nil {
		return Result{
			Error: err,
		}
	}

	from, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return Result{
			Error: fmt.Errorf("castrum: ecs: Service.RemoveComponents: archetype with ID %d not found", loc.ArchetypeID),
		}
	}

	if from.key.containsNone(types...) {
		return Result{}
	}

	for _, t := range types {
		if from.key.contains(t) {
			s.logRemoval(t, entityID)
		}
	}

	removeKey := newKey(types...)
	remaining := from.key
	for i := range remaining {
		remaining[i] &^= removeKey[i]
	}

	// Snapshot surviving values and change ticks in type order before
	// swap-removal reuses the row. Ticks are snapshotted only when the
	// archetype tracks anything.
	oldValues := make([]any, remaining.Len())
	var oldTicks []tickPair
	if from.trackedCount() > 0 {
		oldTicks = make([]tickPair, remaining.Len())
	}
	i := 0
	remaining.each(func(id ComponentID) {
		t := componentIdTypes[id]
		oldValues[i] = from.componentAny(loc.Index, t)
		if oldTicks != nil {
			oldTicks[i] = from.tickPairAt(t, loc.Index)
		}
		i++
	})

	movedID, moved := from.removeEntity(loc.Index)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}

	to := s.store.getOrCreate(keyTypes(remaining)...)
	newIndex := to.insertEntity(entityID)
	i = 0
	remaining.each(func(id ComponentID) {
		t := componentIdTypes[id]
		to.setComponent(newIndex, t, oldValues[i])
		if oldTicks != nil {
			to.setTicks(t, newIndex, oldTicks[i])
		}
		i++
	})
	s.setLocation(entityID, Location{
		ArchetypeID: to.ID(),
		Index:       newIndex,
	})
	s.generation++

	s.store.cleanupEmpty(from)

	return Result{
		Moved:   true,
		MovedID: entityID,
	}
}

// ComponentAs returns the value of type T on entityID. It reports false if
// the entity or component does not exist. Unlike [Service.Component] it does
// not box the value.
func (s *Service) ComponentAs[T any](entityID EntityID) (T, bool) {
	var zero T
	if !s.HasEntity(entityID) {
		return zero, false
	}
	loc := s.locations[entityID-1]
	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return zero, false
	}
	col := arch.columnFor(reflect.TypeFor[T]())
	if col == nil || loc.Index < 0 || loc.Index >= col.len {
		return zero, false
	}
	return col.view[T]()[loc.Index], true
}

// Component returns the value of type t on entityID. It reports false if the
// entity or component does not exist.
func (s *Service) Component(entityID EntityID, t reflect.Type) (any, bool) {
	val, err := s.resolveComponent(entityID, t)
	if err != nil {
		return nil, false
	}

	return val, true
}

// HasComponent reports whether entityID exists and has a component of type T.
func (s *Service) HasComponent[T any](entityID EntityID) bool {
	if !s.HasEntity(entityID) {
		return false
	}
	loc := s.locations[entityID-1]
	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return false
	}

	return arch.hasComponent[T](loc.Index)
}

// Ticks returns when entityID's component of type t was added and last
// written. ok is false if the entity or component does not exist, or t does
// not implement TrackChanges.
func (s *Service) Ticks(entityID EntityID, t reflect.Type) (added, changed uint64, ok bool) {
	loc, err := s.location(entityID)
	if err != nil {
		return 0, 0, false
	}
	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return 0, 0, false
	}
	return arch.Ticks(t, loc.Index)
}

// SetComponent replaces the value of an existing component of type T on
// entityID. value must pass validation. It returns an error if the entity or
// component does not exist, or if the value is invalid; an invalid value
// leaves the stored component unchanged.
//
// The write path is allocation-free: value lands in the typed column
// directly, and validation reads the stored component through a pointer so
// the component is never boxed into an interface.
func (s *Service) SetComponent[T any](entityID EntityID, value T) error {
	loc, err := s.location(entityID)
	if err != nil {
		return err
	}

	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return fmt.Errorf("castrum: ecs: Service.SetComponent: archetype with ID %d not found", loc.ArchetypeID)
	}

	ptr := arch.component[T](loc.Index)
	if ptr == nil {
		return fmt.Errorf("castrum: ecs: Service.SetComponent: component of type %v not found for entity with ID %d", reflect.TypeFor[T](), entityID)
	}
	old := *ptr
	*ptr = value
	if err := validateComponentRef(ptr); err != nil {
		*ptr = old
		return err
	}
	arch.StampChangedT[T](loc.Index, s.tick)
	return nil
}

// UpdateT applies fn to the entity's stored component of type T in place,
// then validates and stamps it. It returns an error if the entity or component
// does not exist, or if the component fn leaves behind fails validation; a
// validation failure restores the component's previous value.
//
// fn mutates the component directly. Validation runs after fn returns; a
// validation failure restores the previous value, but a panicking fn leaves
// its mutations behind. The pointer is only valid for fn's duration, like a
// typed query row. The path is allocation-free; the component is never boxed
// into an interface.
func (s *Service) UpdateT[T any](entityID EntityID, fn func(*T)) error {
	loc, err := s.location(entityID)
	if err != nil {
		return err
	}

	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return fmt.Errorf("castrum: ecs: Service.UpdateT: archetype with ID %d not found", loc.ArchetypeID)
	}

	ptr := arch.component[T](loc.Index)
	if ptr == nil {
		return fmt.Errorf("castrum: ecs: Service.UpdateT: component of type %v not found for entity with ID %d", reflect.TypeFor[T](), entityID)
	}
	old := *ptr
	fn(ptr)
	if err := validateComponentRef(ptr); err != nil {
		*ptr = old
		return err
	}
	arch.StampChangedT[T](loc.Index, s.tick)
	return nil
}

// validateComponentRef validates the component value that ptr points to. The
// assert stores only the pointer in the interface, so the component is never
// copied to the heap.
func validateComponentRef[T any](ptr *T) error {
	if v, ok := any(ptr).(interface {
		Validate() error
	}); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("castrum: ecs: validateComponentRef: component %v: %w", reflect.TypeFor[T](), err)
		}
	}
	return nil
}

// Match returns archetypes containing every required type and none of the
// excluded types, in unspecified order. Use [Service.MatchInto] to reuse a
// buffer.
func (s *Service) Match(required, excluded []reflect.Type) []*Archetype {
	return s.store.matchInto(nil, required, excluded)
}

// MatchInto returns archetypes containing every required type and none of the
// excluded types, in unspecified order. It reuses buf's capacity when possible.
// Pass the returned slice to the next call to retain that capacity.
func (s *Service) MatchInto(buf []*Archetype, required, excluded []reflect.Type) []*Archetype {
	return s.store.matchInto(buf, required, excluded)
}

// StoreGeneration returns a version that changes when archetypes are created
// or empty archetypes are removed. Use [Service.ServiceGeneration] to detect
// changes to their rows.
func (s *Service) StoreGeneration() uint64 {
	return s.store.generation
}

func (s *Service) location(entityID EntityID) (Location, error) {
	if !s.HasEntity(entityID) {
		return Location{}, fmt.Errorf("castrum: ecs: Service.location: entity with ID %d not found", entityID)
	}
	return s.locations[entityID-1], nil
}

func (s *Service) setLocation(entityID EntityID, loc Location) {
	for EntityID(len(s.locations)) < entityID {
		s.locations = append(s.locations, Location{})
		s.alive = append(s.alive, false)
	}
	s.locations[entityID-1] = loc
	s.alive[entityID-1] = true
}

func (s *Service) clearLocation(entityID EntityID) {
	s.locations[entityID-1] = Location{}
	s.alive[entityID-1] = false
}

func keyTypes(k key) []reflect.Type {
	out := make([]reflect.Type, 0, k.Len())
	k.each(func(id ComponentID) {
		out = append(out, componentIdTypes[id])
	})
	return out
}

func validateTypes(types []reflect.Type) error {
	for i, t := range types {
		if t == nil {
			return fmt.Errorf("castrum: ecs: validateTypes: type at index %d is nil", i)
		}
	}
	return nil
}

func validateComponentInput(types []reflect.Type, values []any) error {
	if len(types) != len(values) {
		return fmt.Errorf("castrum: ecs: validateComponentInput: mismatched number of types and values")
	}
	if err := validateTypes(types); err != nil {
		return err
	}
	for i, t := range types {
		v := reflect.ValueOf(values[i])
		if !v.IsValid() || !v.Type().AssignableTo(t) {
			return fmt.Errorf("castrum: ecs: validateComponentInput: value at index %d is not assignable to type %v", i, t)
		}

	}
	return nil
}

func (s *Service) resolveComponent(entityID EntityID, t reflect.Type) (any, error) {
	loc, err := s.location(entityID)
	if err != nil {
		return nil, err
	}

	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return nil, fmt.Errorf("castrum: ecs: Service.resolveComponent: archetype with ID %d not found", loc.ArchetypeID)
	}

	value := arch.componentAny(loc.Index, t)
	if value == nil {
		return nil, fmt.Errorf("castrum: ecs: Service.resolveComponent: component of type %v not found for entity with ID %d", t, entityID)
	}

	return value, nil
}

func validateComponent(value any) error {
	if v, ok := value.(interface{ Validate() error }); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("castrum: ecs: validateComponent: component %T: %w", value, err)
		}
	}
	return nil
}
