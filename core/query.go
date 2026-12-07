package core

import (
	"cmp"
	"fmt"
	"iter"
	"reflect"
	"slices"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

// Entry is a query result bound to one entity's archetype row. Its read
// methods work during the pass and on an entry returned by [Query.First]
// until the next pass. Write methods work only during the pass. Structural
// changes invalidate the entry and may cause methods to panic. Retain
// [Entry.Entity] for later use.
type Entry struct {
	entityID EntityID
	index    int
	pass     *queryPass
}

type queryPass struct {
	world         *World
	arch          *ecs.Archetype
	tick          uint64
	structVersion uint64
	except        map[reflect.Type]bool
	active        bool
}

func (e Entry) checkWritable() {
	if !e.pass.active {
		panic("castrum: entry write after its query pass ended; retain Entry.Entity and write through the entity handle")
	}
}

func (e Entry) view[T any]() []T {
	typ := reflect.TypeFor[T]()
	if e.pass.except[typ] {
		return nil
	}
	return e.pass.arch.Column[T]()
}

func (e Entry) checkLive() {
	if e.pass == nil || e.pass.world.archetypes.ServiceGeneration() != e.pass.structVersion {
		panic("castrum: query entry is stale: the world changed structurally since its pass; retain Entry.Entity and re-read components through the entity instead")
	}
}

// ID returns the identifier of the entity associated with this entry.
func (e Entry) ID() EntityID {
	return e.entityID
}

// Entity returns the handle for the visited entity.
func (e Entry) Entity() Entity {
	return NewEntity(e.entityID)
}

// ChangedOn returns the ticks at which the entity's component of type T was
// added and last written. It panics if T is absent, omitted, or does not
// implement [TrackChanges]. The ticks are comparable with [World.Tick].
func (e Entry) ChangedOn[T any]() (added, changed uint64) {
	e.checkLive()
	typ := reflect.TypeFor[T]()
	if e.view[T]() == nil {
		panic(fmt.Sprintf("castrum: Entry.ChangedOn: type %v is not available on this entry (absent or omitted with Omit)", typ))
	}
	added, changed, ok := e.pass.arch.Ticks(typ, e.index)
	if !ok {
		panic(fmt.Sprintf("castrum: Entry.ChangedOn: type %v does not implement TrackChanges", typ))
	}
	return added, changed
}

// Component returns the visited entity's component of type T. It reports
// false for types the entity lacks or that are excluded with [Query.Omit].
func (e Entry) Component[T any]() (T, bool) {
	e.checkLive()
	view := e.view[T]()
	if e.index >= len(view) {
		var zero T
		return zero, false
	}
	return view[e.index], true
}

// ComponentPtr returns a pointer to the visited entity's component of type T
// for in-place reads and writes, or nil if the entity lacks T or T is excluded
// with [Query.Omit]. Writes through the pointer are not stamped. Use
// [Entry.MarkChanged] when change detection matters.
func (e Entry) ComponentPtr[T any]() *T {
	e.checkLive()
	e.checkWritable()
	view := e.view[T]()
	if e.index >= len(view) {
		return nil
	}
	return &view[e.index]
}

// MarkChanged stamps the pass tick for the component of type T. Call it after
// writing through [Entry.ComponentPtr] when change detection matters. It
// panics if T is absent or omitted, or the pass has ended.
func (e Entry) MarkChanged[T any]() {
	e.checkLive()
	e.checkWritable()
	typ := reflect.TypeFor[T]()
	if e.view[T]() == nil {
		panic(fmt.Sprintf("castrum: Entry.MarkChanged: type %v is not available on this entry (absent or omitted with Omit)", typ))
	}
	e.pass.arch.StampChanged(typ, e.index, e.pass.tick)
}

// Query selects entities by component presence and optional predicates.
// Configure it with [Query.Require], [Query.Exclude], [Query.Omit],
// [Query.Where], [Query.Added], and [Query.Changed], then iterate its results
// with [Query.Execute]. Filter changes between passes take effect on the next
// execution.
//
// Each entry exposes every component of its entity except types hidden by
// [Query.Omit]. Added and Changed compare ticks of required components against
// this query's watermark. On the first pass, they admit every row that passes
// the other filters. Keep queries across ticks to retain their watermarks.
type Query struct {
	world   *World
	with    []reflect.Type
	without []reflect.Type
	except  map[reflect.Type]bool
	where   func(e Entry) bool
	added   bool
	changed bool

	matches    []*ecs.Archetype
	pass       queryPass
	matchValid bool
	iterating  bool
	lastTick   uint64
	hasRun     bool

	lastStoreGeneration uint64
	lastContentVersion  []uint64
	passContentVersion  []uint64
}

// NewQuery creates a dynamic query over world. Use it when the component set
// is not statically known. Otherwise, prefer [NewQuery1] through [NewQuery6].
func NewQuery(world *World) *Query {
	return &Query{world: world}
}

// Require adds component types that an entity must have to match. Pass zero
// values as type markers. Nil and pointer values cause a panic. Entries can
// access other component types too. Use [Query.Omit] to hide them.
func (q *Query) Require(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: Require: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: Require: pointer types are not allowed, component types must be non-pointer")
		}
		q.with = append(q.with, typ)
		q.matchValid = false
	}
	return q
}

// Exclude adds component types that an entity must not have to match. Pass
// zero values as type markers. Nil and pointer values cause a panic.
func (q *Query) Exclude(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: Exclude: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: Exclude: pointer types are not allowed, component types must be non-pointer")
		}
		q.without = append(q.without, typ)
		q.matchValid = false
	}
	return q
}

// Omit hides component types from entries without excluding their entities.
// [Entry.Component] reports false and [Entry.ComponentPtr] returns nil for
// omitted types. [Entry.ChangedOn] and [Entry.MarkChanged] panic. Pass zero
// values as type markers. Nil and pointer values cause a panic. Use
// [Query.Exclude] to exclude entities from matching.
func (q *Query) Omit(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: Omit: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: Omit: pointer types are not allowed, component types must be non-pointer")
		}
		if q.except == nil {
			q.except = make(map[reflect.Type]bool)
		}
		q.except[typ] = true
	}
	return q
}

// Where sets a predicate that an entity must satisfy to match, replacing any
// previous predicate. Passing nil clears it. The predicate runs after the
// change filters and can access any component through [Entry.Component],
// except types hidden by [Query.Omit]. Use [Query.Require] or [Query.Exclude]
// for component-presence filters.
func (q *Query) Where(predicate func(e Entry) bool) *Query {
	q.where = predicate
	return q
}

// Added matches entities with a required component added after the previous
// pass's tick. It panics if no required type implements [TrackChanges].
// Untracked types are ignored. If [Query.Changed] is also set, either filter
// can match a row.
func (q *Query) Added() *Query {
	q.requireTrackedWith("Added")
	q.added = true
	return q
}

// Changed matches entities with a required component stamped as changed after
// the previous pass's tick. Additions count as changes. It panics if no
// required type implements [TrackChanges]. Untracked types are ignored.
//
// Writes at the same tick as the previous pass are not visible to this query.
// Run change-detection systems after the systems that write their components.
// Multiple writes between passes produce one match. See [Query.Added] for
// combining change filters.
func (q *Query) Changed() *Query {
	q.requireTrackedWith("Changed")
	q.changed = true
	return q
}

func (q *Query) requireTrackedWith(filter string) {
	for _, t := range q.with {
		if tracksChanges(t) {
			return
		}
	}
	panic(fmt.Sprintf("castrum: %s: no type in Require implements TrackChanges", filter))
}

func (q *Query) matchesChange(a *ecs.Archetype, index int) bool {
	if !q.hasRun {
		return true
	}
	for _, t := range q.with {
		added, changed, ok := a.Ticks(t, index)
		if !ok {
			continue
		}
		if q.added && added > q.lastTick {
			return true
		}
		if q.changed && changed > q.lastTick {
			return true
		}
	}
	return false
}

// Execute yields entries for matching entities in stable order while the
// world's structure is unchanged. Breaking the range stops the pass, and the
// query can be executed again immediately. Each completed pass records its
// starting [World.Tick] as the query's Added and Changed watermark, even when
// stopped early. Unvisited matches are not replayed automatically.
//
// A query cannot be executed recursively. Use a separate query for nested
// iteration. Do not spawn or destroy entities, or add or remove components,
// during a pass. These changes invalidate the iteration and may cause a panic.
// Collect entities during the pass and apply structural changes afterward.
// Updating component values through an [Entry] is allowed.
func (q *Query) Execute() iter.Seq[Entry] {
	return func(yield func(Entry) bool) {
		if q.iterating {
			panic("castrum: query is already executing; create a separate query for nested iteration")
		}
		q.iterating = true
		q.pass.active = true
		defer func() {
			q.iterating = false
			q.pass.active = false
		}()

		tick := q.world.archetypes.Tick()
		filterChanges := q.added || q.changed

		gen := q.world.archetypes.StoreGeneration()
		if !q.matchValid || gen != q.lastStoreGeneration {
			q.matches = q.world.archetypes.MatchInto(q.matches, q.with, q.without)
			slices.SortFunc(q.matches, byArchetypeID)
			q.lastStoreGeneration = gen
			q.matchValid = true
			q.lastContentVersion = make([]uint64, len(q.matches))
			q.passContentVersion = make([]uint64, len(q.matches))
		}
		// Capture versions before callbacks so later-tick writes remain visible
		// to the next pass.
		if filterChanges {
			for i, a := range q.matches {
				q.passContentVersion[i] = a.ContentVersion()
			}
		}
		q.pass.world = q.world
		q.pass.structVersion = q.world.archetypes.ServiceGeneration()
		q.pass.except = q.except
		checkStructural := func() {
			if q.world.archetypes.ServiceGeneration() != q.pass.structVersion {
				panic("castrum: query iteration invalidated: an entity was created or destroyed, or a component was added or removed, during the pass; collect entities during the pass and apply structural changes after Execute returns")
			}
		}
		stopped := false
	rows:
		for archIndex, archetype := range q.matches {
			if filterChanges && q.skipUnchanged(archIndex) {
				continue
			}
			q.pass.arch, q.pass.tick = archetype, tick
			entry := Entry{pass: &q.pass}
			archetype.EachEntity(func(index int, id EntityID) bool {
				entry.entityID, entry.index = id, index
				if filterChanges && !q.matchesChange(archetype, index) {
					return true
				}
				if q.where != nil && !q.where(entry) {
					checkStructural()
					return true
				}
				if !yield(entry) {
					stopped = true
					return false
				}
				checkStructural()
				return true
			})
			if stopped {
				break rows
			}
		}
		if filterChanges {
			q.lastContentVersion, q.passContentVersion = q.passContentVersion, q.lastContentVersion
		}
		q.lastTick, q.hasRun = tick, true
	}
}

func (q *Query) skipUnchanged(archIndex int) bool {
	if !q.hasRun || !(q.added || q.changed) {
		return false
	}
	return q.matches[archIndex].ContentVersion() == q.lastContentVersion[archIndex]
}

// First returns the first entry yielded by the query and whether a match exists.
// Like an early-stopped [Query.Execute] pass, it advances the watermark.
func (q *Query) First() (Entry, bool) {
	var result Entry
	found := false
	for e := range q.Execute() {
		result = e
		found = true
		break
	}
	return result, found
}

func byArchetypeID(a, b *ecs.Archetype) int {
	return cmp.Compare(a.ID(), b.ID())
}
