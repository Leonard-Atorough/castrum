// Package ecs stores entities in archetypes grouped by component type sets.
// [Service] manages entity locations and component values across those archetypes.
package ecs

import (
	"math/bits"
	"reflect"
	"slices"
	"strings"
)

const (
	fnvOffsetBasis64  = 14695981039346656037
	fnvPrime64        = 1099511628211
	maxComponentTypes = 256
)

type archetypeID uint64

// EntityID identifies an entity within a [Service]. Zero is not a valid ID.
type EntityID uint64

// ComponentID identifies a component type within the process.
type ComponentID uint32

var (
	componentTypeIDs = make(map[reflect.Type]ComponentID)
	nextComponentID  ComponentID
	componentIdTypes []reflect.Type
)

func componentID(t reflect.Type) ComponentID {
	if id, ok := componentTypeIDs[t]; ok {
		return id
	}
	id := nextComponentID
	if id >= maxComponentTypes {
		panic("maximum number of component types exceeded")
	}
	nextComponentID++
	componentTypeIDs[t] = id
	componentIdTypes = append(componentIdTypes, t)
	return id
}

type key [4]uint64 // bitset, up to 256 component types

type hash uint64

func newKey(types ...reflect.Type) key {
	var k key
	for _, t := range types {
		id := componentID(t)
		k[id/64] |= 1 << (id % 64)
	}
	return k
}

func (k key) hash() hash {
	var h uint64 = fnvOffsetBasis64
	for _, id := range k {
		h ^= uint64(id)
		h *= fnvPrime64
	}
	return hash(h)
}

func (k key) equals(other key) bool {
	return k == other
}

func (k key) contains(t reflect.Type) bool {
	id := componentID(t)
	return k[id/64]&(1<<(id%64)) != 0
}

func (k key) containsAllKey(other key) bool {
	for i := range k {
		if k[i]&other[i] != other[i] {
			return false
		}
	}
	return true
}

func (k key) disjointKey(other key) bool {
	for i := range k {
		if k[i]&other[i] != 0 {
			return false
		}
	}
	return true
}

func (k key) containsAll(types ...reflect.Type) bool {
	return k.containsAllKey(newKey(types...))
}

func (k key) containsNone(types ...reflect.Type) bool {
	return k.disjointKey(newKey(types...))
}

// Len returns the number of component types in the key.
func (k key) Len() int {
	count := 0
	for _, v := range k {
		count += bits.OnesCount64(v)
	}
	return count
}

// String returns the component types in the key as a bracketed list.
func (k key) String() string {
	strs := []string{}
	for i, v := range k {
		for v != 0 {
			lsb := v & -v
			bit := bits.TrailingZeros64(lsb)
			strs = append(strs, componentIdTypes[i*64+bit].String())
			v &= v - 1
		}
	}
	return "[" + strings.Join(strs, ", ") + "]"
}

// each calls fn for every set bit in the key, in ascending ComponentID order.
func (k key) each(fn func(ComponentID)) {
	for word, v := range k {
		for v != 0 {
			bit := bits.TrailingZeros64(v)
			fn(ComponentID(word*64 + bit))
			v &= v - 1
		}
	}
}

const initialColumnCapacity = 16

// trackChangesType matches core.TrackChanges without importing core.
var trackChangesType = reflect.TypeOf((*interface{ TrackChanges() })(nil)).Elem()

func isTracked(t reflect.Type) bool {
	return t != nil && t.Implements(trackChangesType)
}

type changeTicks struct {
	added   []uint64
	changed []uint64
}

type tickPair struct {
	added   uint64
	changed uint64
}

// Archetype groups entities that share the same component types.
//
// Component columns and tracked change ticks share the entity ID row order.
type Archetype struct {
	archetypeID
	key            key
	entityIDs      []EntityID
	columns        []*column
	tracks         []*changeTicks
	contentVersion uint64
}

func newArchetype(id archetypeID, key key) *Archetype {
	columns := make([]*column, int(nextComponentID))
	var tracks []*changeTicks
	key.each(func(id ComponentID) {
		typ := componentIdTypes[id]
		columns[id] = newColumnPtr(typ, initialColumnCapacity)
		if isTracked(typ) {
			if tracks == nil {
				tracks = make([]*changeTicks, int(nextComponentID))
			}
			tracks[id] = &changeTicks{
				added:   make([]uint64, 0, initialColumnCapacity),
				changed: make([]uint64, 0, initialColumnCapacity),
			}
		}
	})
	return &Archetype{
		archetypeID: id,
		key:         key,
		entityIDs:   make([]EntityID, 0, initialColumnCapacity),
		columns:     columns,
		tracks:      tracks,
	}
}

func (a *Archetype) columnFor(typ reflect.Type) *column {
	id, ok := componentTypeIDs[typ]
	if !ok || int(id) >= len(a.columns) {
		return nil
	}
	return a.columns[id]
}

func (a *Archetype) trackFor(typ reflect.Type) *changeTicks {
	id, ok := componentTypeIDs[typ]
	if !ok || a.tracks == nil || int(id) >= len(a.tracks) {
		return nil
	}
	return a.tracks[id]
}

func (a *Archetype) trackedCount() int {
	n := 0
	for _, tr := range a.tracks {
		if tr != nil {
			n++
		}
	}
	return n
}

// ID returns the archetype's identifier within its store.
func (a *Archetype) ID() archetypeID {
	return a.archetypeID
}

// Key returns the bitset of component types shared by every entity in the
// archetype. The returned array is a copy.
func (a *Archetype) Key() key {
	return a.key
}

// EntityIDs returns a copy of the entity IDs in row order.
func (a *Archetype) EntityIDs() []EntityID {
	return slices.Clone(a.entityIDs)
}

// Len returns the number of entities in the archetype.
func (a *Archetype) Len() int {
	return len(a.entityIDs)
}

// ContentVersion returns a version that changes when entities enter or leave
// the archetype or a tracked component is stamped as changed. Direct writes
// do not change the version unless followed by [Archetype.StampChanged].
// The version is independent of the world's change tick.
func (a *Archetype) ContentVersion() uint64 {
	return a.contentVersion
}

func (a *Archetype) insertEntity(entityID EntityID) int {
	a.entityIDs = append(a.entityIDs, entityID)
	a.key.each(func(id ComponentID) {
		a.columns[id].grow(1)
		if a.tracks != nil {
			if tr := a.tracks[id]; tr != nil {
				tr.added = append(tr.added, 0)
				tr.changed = append(tr.changed, 0)
			}
		}
	})

	a.contentVersion++
	return len(a.entityIDs) - 1
}

func (a *Archetype) insertEntities(entityIDs []EntityID) int {
	start := len(a.entityIDs)
	a.entityIDs = append(a.entityIDs, entityIDs...)
	a.key.each(func(id ComponentID) {
		a.columns[id].grow(len(entityIDs))
		if a.tracks != nil {
			tr := a.tracks[id]
			if tr == nil {
				return
			}
			oldLen := len(tr.added)
			tr.added = slices.Grow(tr.added, len(entityIDs))[:oldLen+len(entityIDs)]
			tr.changed = slices.Grow(tr.changed, len(entityIDs))[:oldLen+len(entityIDs)]
			clear(tr.added[oldLen:])
			clear(tr.changed[oldLen:])
		}
	})

	a.contentVersion++
	return start
}

func (a *Archetype) removeEntity(index int) (movedID EntityID, moved bool) {
	lastIndex := len(a.entityIDs) - 1
	if index < 0 || index > lastIndex {
		return 0, false // 0 is the zero value for entityID
	}
	if index != lastIndex {
		a.entityIDs[index] = a.entityIDs[lastIndex]
		movedID = a.entityIDs[index]
		moved = true
	}
	a.entityIDs = a.entityIDs[:lastIndex]

	a.key.each(func(id ComponentID) {
		a.columns[id].swapRemove(index)
		if a.tracks != nil {
			if tr := a.tracks[id]; tr != nil {
				if index != lastIndex {
					tr.added[index] = tr.added[lastIndex]
					tr.changed[index] = tr.changed[lastIndex]
				}
				tr.added[lastIndex] = 0
				tr.changed[lastIndex] = 0
				tr.added = tr.added[:lastIndex]
				tr.changed = tr.changed[:lastIndex]
			}
		}
	})

	a.contentVersion++
	return movedID, moved
}

func (a *Archetype) stampAdded(typ reflect.Type, index int, tick uint64) {
	tr := a.trackFor(typ)
	if tr == nil {
		return
	}
	if index >= 0 && index < len(tr.added) {
		tr.added[index] = tick
		tr.changed[index] = tick
	}
}

func (a *Archetype) stampAddedT[T any](index int, tick uint64) {
	a.stampAdded(reflect.TypeFor[T](), index, tick)
}

func (a *Archetype) stampAddedRange(typ reflect.Type, start, end int, tick uint64) {
	tr := a.trackFor(typ)
	if tr == nil {
		return
	}
	for i := max(start, 0); i < min(end, len(tr.added)); i++ {
		tr.added[i] = tick
		tr.changed[i] = tick
	}
}

// StampChanged records tick for the component at index if typ is tracked and the row exists.
func (a *Archetype) StampChanged(typ reflect.Type, index int, tick uint64) {
	if tr := a.trackFor(typ); tr != nil && index >= 0 && index < len(tr.changed) {
		tr.changed[index] = tick
		a.contentVersion++
	}
}

// StampChangedT records tick for type T.
func (a *Archetype) StampChangedT[T any](index int, tick uint64) {
	a.StampChanged(reflect.TypeFor[T](), index, tick)
}

// AddedTicks returns the added-tick column for typ, or nil if typ is untracked.
// The slice aliases archetype storage and must not be modified or retained
// across structural changes.
func (a *Archetype) AddedTicks(typ reflect.Type) []uint64 {
	if tr := a.trackFor(typ); tr != nil {
		return tr.added
	}
	return nil
}

// ChangedTicks returns the changed-tick column for typ, or nil if typ is
// untracked. The slice aliases archetype storage and must not be modified or
// retained across structural changes.
func (a *Archetype) ChangedTicks(typ reflect.Type) []uint64 {
	if tr := a.trackFor(typ); tr != nil {
		return tr.changed
	}
	return nil
}

// Ticks returns when a tracked component was added and last written.
// It reports false for untracked types and out-of-range rows.
func (a *Archetype) Ticks(typ reflect.Type, index int) (added, changed uint64, ok bool) {
	tr := a.trackFor(typ)
	if tr == nil || index < 0 || index >= len(tr.added) {
		return 0, 0, false
	}
	return tr.added[index], tr.changed[index], true
}

func (a *Archetype) tickPairAt(typ reflect.Type, index int) tickPair {
	added, changed, _ := a.Ticks(typ, index)
	return tickPair{added: added, changed: changed}
}

func (a *Archetype) setTicks(typ reflect.Type, index int, pair tickPair) {
	if tr := a.trackFor(typ); tr != nil && index >= 0 && index < len(tr.added) {
		tr.added[index] = pair.added
		tr.changed[index] = pair.changed
	}
}

func (a *Archetype) setComponent(index int, typ reflect.Type, value any) bool {
	col := a.columnFor(typ)
	if col == nil || index < 0 || index >= col.len {
		return false
	}
	v := reflect.ValueOf(value)
	if !v.IsValid() || !v.Type().AssignableTo(typ) {
		return false
	}
	col.slice().Index(index).Set(v)
	return true
}

func (a *Archetype) setComponentT[T any](index int, value T) bool {
	col := a.columnFor(reflect.TypeFor[T]())
	if col == nil || index < 0 || index >= col.len {
		return false
	}
	*col.at[T](index) = value
	return true
}

// hasComponent reports whether the row has a stored value for typ, without
// boxing it.
func (a *Archetype) hasComponent[T any](index int) bool {
	col := a.columnFor(reflect.TypeFor[T]())
	return col != nil && index >= 0 && index < col.len
}

func (a *Archetype) component[T any](index int) *T {
	col := a.columnFor(reflect.TypeFor[T]())
	if col == nil || index < 0 || index >= col.len {
		return nil
	}
	return col.at[T](index)
}

func (a *Archetype) componentAny(index int, typ reflect.Type) any {
	col := a.columnFor(typ)
	if col == nil || index < 0 || index >= col.len {
		return nil
	}
	return col.slice().Index(index).Interface()
}

// Column returns the column for T, or nil if T is absent. The slice aliases
// archetype storage and must not be retained across structural changes. Call
// [Archetype.StampChanged] after writing to a tracked component.
func (a *Archetype) Column[T any]() []T {
	col := a.columnFor(reflect.TypeFor[T]())
	if col == nil {
		return nil
	}
	return col.view[T]()
}

// EachEntity calls yield for each entity's row index and ID until yield
// returns false. Do not structurally modify the archetype during iteration.
func (a *Archetype) EachEntity(yield func(index int, entityID EntityID) bool) {
	for i, entityID := range a.entityIDs {
		if !yield(i, entityID) {
			return
		}
	}
}

type store struct {
	archetypes map[archetypeID]*Archetype
	byHash     map[hash]archetypeID
	byType     []map[archetypeID]struct{}
	all        map[archetypeID]struct{}
	generation uint64
	nextID     archetypeID
}

func newArchetypes() *store {
	return &store{
		archetypes: make(map[archetypeID]*Archetype),
		byHash:     make(map[hash]archetypeID),
		all:        make(map[archetypeID]struct{}),
		nextID:     1,
	}
}

func (s *store) nextArchetypeID() archetypeID {
	id := s.nextID
	s.nextID++
	return id
}

func (s *store) getOrCreate(types ...reflect.Type) *Archetype {
	key := newKey(types...)
	hash := key.hash()
	if id, ok := s.byHash[hash]; ok {
		if archetype := s.archetypes[id]; archetype.key.equals(key) {
			return archetype
		}

		for _, archetype := range s.archetypes {
			if archetype.key.equals(key) {
				return archetype
			}
		}
	}

	id := s.nextArchetypeID()
	archetype := newArchetype(id, key)
	s.byHash[hash] = id
	s.archetypes[id] = archetype
	s.all[id] = struct{}{}
	key.each(func(t ComponentID) {
		for uint64(len(s.byType)) <= uint64(t) {
			s.byType = append(s.byType, nil)
		}
		set := s.byType[t]
		if set == nil {
			set = make(map[archetypeID]struct{})
			s.byType[t] = set
		}
		set[id] = struct{}{}
	})

	s.generation++
	return archetype
}

func (s *store) get(id archetypeID) (*Archetype, bool) {
	archetype, ok := s.archetypes[id]
	return archetype, ok
}

func (s *store) matchInto(buf []*Archetype, required, excluded []reflect.Type) []*Archetype {
	buf = buf[:0]
	reqKey := newKey(required...)
	exclKey := newKey(excluded...)
	req := make([]ComponentID, len(required))
	for i, t := range required {
		req[i] = componentID(t)
	}
	setOf := func(id ComponentID) map[archetypeID]struct{} {
		if int(id) >= len(s.byType) {
			return nil
		}
		return s.byType[id]
	}
	var candidates map[archetypeID]struct{}
	if len(req) == 0 {
		candidates = s.all
	} else {
		candidates = setOf(req[0])
		for _, id := range req[1:] {
			if set := setOf(id); len(set) < len(candidates) {
				candidates = set
			}
		}
	}
	for archID := range candidates {
		a := s.archetypes[archID]
		if a == nil {
			continue
		}
		if a.key.containsAllKey(reqKey) && a.key.disjointKey(exclKey) {
			buf = append(buf, a)
		}
	}
	return buf
}

func (s *store) cleanupEmpty(archetype *Archetype) {
	if archetype.Len() != 0 {
		return
	}
	id := archetype.ID()
	delete(s.archetypes, id)
	delete(s.all, id)
	archetype.Key().each(func(t ComponentID) {
		delete(s.byType[t], id)
	})
	if hash := archetype.Key().hash(); s.byHash[hash] == id {
		delete(s.byHash, hash)
	}
	s.generation++
}

// Len returns the number of archetypes in the store.
func (s *store) Len() int {
	return len(s.archetypes)
}
