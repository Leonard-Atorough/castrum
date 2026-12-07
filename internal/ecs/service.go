package ecs

import (
	"fmt"
	"reflect"
	"slices"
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

// Service manages entities, their component values, and their archetype locations.
// It owns entity ID allocation: IDs are minted densely from 1, which is what
// makes the slice-indexed location store safe.
type Service struct {
	// store owns the entity archetypes.
	store *store
	// locations and alive are indexed by entity ID - 1.
	locations []Location
	alive     []bool
	// nextID is the next entity ID to mint. Zero means exhausted.
	nextID EntityID
	// tick is the current change tick, advanced by [Service.AdvanceTick]. Writes stamp
	// tracked rows with it.
	tick uint64
	// structVersion increments on every structural mutation: entity creation
	// or destruction and archetype migration. Iterators compare it to detect
	// that stored row indices may have moved.
	structVersion uint64
	// removals holds per-type removal records for the current tick window,
	// created lazily on the first tracked removal. Rotates on [Service.AdvanceTick].
	removals map[reflect.Type][]Removal
	// prevRemovals holds the previous tick window's removals. Rotates on
	// [Service.AdvanceTick].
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

// StructVersion returns the number of structural mutations since creation:
// entity creation, destruction, and archetype migration. Component value
// writes do not change it. Snapshot it and compare later to detect that
// stored row indices may have moved.
func (s *Service) StructVersion() uint64 {
	return s.structVersion
}

// AdvanceTick advances the change tick by one and rotates the removal
// window: records from the tick that just ended stay readable until the next
// advance, then are dropped.
func (s *Service) AdvanceTick() {
	s.tick++
	// rotate removals, drop old ones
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
// types and values. Types and values must have the same length; each value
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
		return 0, fmt.Errorf("entity IDs exhausted")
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
		return fmt.Errorf("entity with ID %d already exists", entityID)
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
	s.structVersion++
	return nil
}

// CreateBatch mints count fresh entity IDs and adds an entity for each with the
// same component types and values. The same validation rules as [Service.Create]
// apply. It returns an error if count is not positive, IDs are exhausted, or
// validation fails; on error no entities are created.
func (s *Service) CreateBatch(count int, types []reflect.Type, values []any) ([]EntityID, error) {
	if count <= 0 {
		return nil, fmt.Errorf("count must be positive")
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
		return nil, fmt.Errorf("entity IDs exhausted")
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
		col := arch.columns[t]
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
	s.structVersion++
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
			Error: fmt.Errorf("archetype with ID %d not found", loc.ArchetypeID),
		}
	}

	for _, t := range arch.key {
		s.logRemoval(t, entityID)
	}
	movedID, moved := arch.removeEntity(loc.Index)
	s.clearLocation(entityID)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}
	s.structVersion++
	s.store.cleanupEmpty(arch)

	return Result{
		Moved:   moved,
		MovedID: movedID,
	}
}

// AddComponents attaches or replaces components on an existing entity.
// Existing values for unspecified types are preserved. If all specified types
// are already present, their values are replaced without migration. Component
// values must be assignable to their corresponding types and pass validation;
// invalid input leaves the entity unchanged.
//
// The result reports errors in [Result.Error]. [Result.Moved] and
// [Result.MovedID] identify the target entity when it migrates; they do not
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
			Error: fmt.Errorf("archetype with ID %d not found", loc.ArchetypeID),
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
	if len(from.tracks) > 0 {
		oldTicks = make([]tickPair, oldKey.Len())
	}
	for i, t := range oldKey {
		oldValues[i] = from.componentAny(loc.Index, t)
		if oldTicks != nil {
			oldTicks[i] = from.tickPairAt(t, loc.Index)
		}
	}

	movedID, moved := from.removeEntity(loc.Index)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}

	to := s.store.getOrCreate(append(slices.Clone(oldKey), types...)...)
	newIndex := to.insertEntity(entityID)
	for i, t := range oldKey {
		to.setComponent(newIndex, t, oldValues[i])
		if oldTicks != nil {
			to.setTicks(t, newIndex, oldTicks[i])
		}
	}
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
	s.structVersion++

	s.store.cleanupEmpty(from)

	return Result{
		Moved:   true,
		MovedID: entityID,
	}
}

// RemoveComponents detaches the specified component types from an existing
// entity. Types the entity does not have are ignored; remaining values are
// preserved when it migrates to the archetype for its remaining types.
// Removing all components leaves the entity in an empty archetype. Tracked
// component removals are recorded in [Service.Removals].
//
// The result reports errors in [Result.Error]. [Result.Moved] and
// [Result.MovedID] identify the target entity when it migrates; they do not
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
			Error: fmt.Errorf("archetype with ID %d not found", loc.ArchetypeID),
		}
	}

	// Fast path: nothing to remove, nothing migrates.
	if from.key.containsNone(types...) {
		return Result{}
	}

	for _, t := range types {
		if from.key.contains(t) {
			s.logRemoval(t, entityID)
		}
	}

	remaining := make(key, 0, from.key.Len())
	for _, t := range from.key {
		if !slices.Contains(types, t) {
			remaining = append(remaining, t)
		}
	}

	// Snapshot surviving values and change ticks in type order before
	// swap-removal reuses the row. Ticks are snapshotted only when the
	// archetype tracks anything.
	oldValues := make([]any, remaining.Len())
	var oldTicks []tickPair
	if len(from.tracks) > 0 {
		oldTicks = make([]tickPair, remaining.Len())
	}
	for i, t := range remaining {
		oldValues[i] = from.componentAny(loc.Index, t)
		if oldTicks != nil {
			oldTicks[i] = from.tickPairAt(t, loc.Index)
		}
	}

	movedID, moved := from.removeEntity(loc.Index)
	if moved {
		s.setLocation(movedID, Location{
			ArchetypeID: loc.ArchetypeID,
			Index:       loc.Index,
		})
	}

	to := s.store.getOrCreate(remaining...)
	newIndex := to.insertEntity(entityID)
	for i, t := range remaining {
		to.setComponent(newIndex, t, oldValues[i])
		if oldTicks != nil {
			to.setTicks(t, newIndex, oldTicks[i])
		}
	}
	s.setLocation(entityID, Location{
		ArchetypeID: to.ID(),
		Index:       newIndex,
	})
	s.structVersion++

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
	col := arch.columns[reflect.TypeFor[T]()]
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

// HasComponent reports whether entityID exists and has a component of type t.
func (s *Service) HasComponent(entityID EntityID, t reflect.Type) bool {
	if !s.HasEntity(entityID) {
		return false
	}
	loc := s.locations[entityID-1]
	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return false
	}

	return arch.hasComponent(loc.Index, t)
}

// SetComponent replaces the value of an existing component on entityID.
// value must be assignable to t and pass validation. It returns an error if
// the entity or component does not exist, or if the value is invalid.
func (s *Service) SetComponent(entityID EntityID, t reflect.Type, value any) error {
	loc, err := s.location(entityID)
	if err != nil {
		return err
	}

	arch, ok := s.store.get(loc.ArchetypeID)
	if !ok {
		return fmt.Errorf("archetype with ID %d not found", loc.ArchetypeID)
	}

	if err := validateComponent(value); err != nil {
		return err
	}
	if !arch.hasComponent(loc.Index, t) {
		return fmt.Errorf("component of type %v not found for entity with ID %d", t, entityID)
	}

	success := arch.setComponent(loc.Index, t, value)
	if !success {
		return fmt.Errorf("failed to set component of type %v for entity with ID %d", t, entityID)
	}
	arch.StampChanged(t, loc.Index, s.tick)
	return nil
}

// Match returns archetypes containing every required type and none of the
// excluded types. The returned slice is newly allocated; use [Service.MatchInto]
// to reuse a buffer.
func (s *Service) Match(required, excluded []reflect.Type) []*Archetype {
	return s.store.matchInto(nil, required, excluded)
}

// MatchInto returns archetypes containing every required type and none of the
// excluded types, reusing buf's capacity when possible. Pass the returned
// slice to the next call to retain that capacity.
func (s *Service) MatchInto(buf []*Archetype, required, excluded []reflect.Type) []*Archetype {
	return s.store.matchInto(buf, required, excluded)
}

// Generation returns the store generation, which changes when archetypes are
// created or empty archetypes are removed.
func (s *Service) Generation() uint64 {
	return s.store.generation
}

func (s *Service) location(entityID EntityID) (Location, error) {
	if !s.HasEntity(entityID) {
		return Location{}, fmt.Errorf("entity with ID %d not found", entityID)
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

func validateTypes(types []reflect.Type) error {
	for i, t := range types {
		if t == nil {
			return fmt.Errorf("type at index %d is nil", i)
		}
	}
	return nil
}

func validateComponentInput(types []reflect.Type, values []any) error {
	if len(types) != len(values) {
		return fmt.Errorf("mismatched number of types and values")
	}
	if err := validateTypes(types); err != nil {
		return err
	}
	for i, t := range types {
		v := reflect.ValueOf(values[i])
		if !v.IsValid() || !v.Type().AssignableTo(t) {
			return fmt.Errorf("value at index %d is not assignable to type %v", i, t)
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
		return nil, fmt.Errorf("archetype with ID %d not found", loc.ArchetypeID)
	}

	value := arch.componentAny(loc.Index, t)
	if value == nil {
		return nil, fmt.Errorf("component of type %v not found for entity with ID %d", t, entityID)
	}

	return value, nil
}

func validateComponent(value any) error {
	if v, ok := value.(interface{ Validate() error }); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("component %T: %w", value, err)
		}
	}
	return nil
}
