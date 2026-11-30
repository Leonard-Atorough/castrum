package core

import (
	"cmp"
	"fmt"
	"iter"
	"reflect"
	"slices"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

// Entry is a query result for one entity, bound to its archetype row. Use its
// component methods while visiting the entity, or on an entry returned by
// [Query.First] before the query executes again. Structural changes invalidate
// component access and may cause these methods to panic. Retain [Entry.Entity]
// instead for later use.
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
}

// view returns the entry's typed column for T, or nil when the entity lacks T
// or T is excluded with [Query.Except].
func (e Entry) view[T any]() []T {
	typ := reflect.TypeFor[T]()
	if e.pass.except[typ] {
		return nil
	}
	return ecs.TypedView[T](e.pass.arch.Column(typ))
}

func (e Entry) checkLive() {
	if e.pass == nil || e.pass.world.archetypes.StructVersion() != e.pass.structVersion {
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

// SetComponent overwrites the visited entity's component of type T. The entity
// must have T and T must not be excluded with [Query.Except]; otherwise it
// panics. The write bypasses [Validatable]. If T implements [TrackChanges], it
// stamps the row with the [World.Tick] captured at the start of the pass.
func (e Entry) SetComponent[T any](value T) {
	e.checkLive()
	typ := reflect.TypeFor[T]()
	col := e.view[T]()
	if col == nil {
		panic(fmt.Sprintf("castrum: Entry.Set: type %v is not available on this entry (absent or excluded with Except)", typ))
	}
	col[e.index] = value
	e.pass.arch.StampChanged(typ, e.index, e.pass.tick)
}

// Update applies fn to the visited entity's component of type T and writes
// the result back. The entity must have T and T must not be excluded with
// [Query.Except]; otherwise it panics. Like [Entry.SetComponent], the write
// bypasses [Validatable] and stamps the row's change tick when T implements
// [TrackChanges].
func (e Entry) Update[T any](fn func(*T)) {
	e.checkLive()
	typ := reflect.TypeFor[T]()
	view := e.view[T]()
	var value T

	if view == nil {
		panic(fmt.Sprintf("castrum: Entry.Update: type %v is not available on this entry (absent or excluded with Except)", typ))
	}
	if e.index >= len(view) {
		panic(fmt.Sprintf("castrum: Entry.Update: row %d is out of range for type %v", e.index, typ))
	}

	value = view[e.index]
	fn(&value)
	view[e.index] = value
	e.pass.arch.StampChanged(typ, e.index, e.pass.tick)
}

// ChangedOn returns the world change ticks at which the visited entity's
// component of type T was added and most recently written. The entity must
// have T and T must not be excluded with [Query.Except], and T must implement
// [TrackChanges]; otherwise it panics. The ticks are comparable with
// [World.Tick].
func (e Entry) ChangedOn[T any]() (added, changed uint64) {
	e.checkLive()
	typ := reflect.TypeFor[T]()
	if e.view[T]() == nil {
		panic(fmt.Sprintf("castrum: Entry.ChangedOn: type %v is not available on this entry (absent or excluded with Except)", typ))
	}
	added, changed, ok := e.pass.arch.Ticks(typ, e.index)
	if !ok {
		panic(fmt.Sprintf("castrum: Entry.ChangedOn: type %v does not implement TrackChanges", typ))
	}
	return added, changed
}

// Component returns the visited entity's component of type T. It reports
// false for types the entity lacks or that are excluded with [Query.Except].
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
// with [Query.Except]. Writes through the pointer are not stamped; use
// [Entry.Update] or [Entry.MarkChanged] when change detection matters.
func (e Entry) ComponentPtr[T any]() *T {
	e.checkLive()
	view := e.view[T]()
	if e.index >= len(view) {
		return nil
	}
	return &view[e.index]
}

// MarkChanged stamps the row's change tick for component type T, as if T were
// written through [Entry.SetComponent] or [Entry.Update]. It panics if T is
// not available on this entry.
func (e Entry) MarkChanged[T any]() {
	e.checkLive()
	typ := reflect.TypeFor[T]()
	if e.view[T]() == nil {
		panic(fmt.Sprintf("castrum: Entry.MarkChanged: type %v is not available on this entry (absent or excluded with Except)", typ))
	}
	e.pass.arch.StampChanged(typ, e.index, e.pass.tick)
}

// Query selects entities by component presence and optional predicates.
// Configure it with [Query.With], [Query.Without], [Query.Except],
// [Query.Where], [Query.Added], and [Query.Changed], then iterate its results
// with [Query.Execute]. Filter changes between passes take effect on the next
// execution.
//
// Each entry exposes every component of its entity except types excluded with
// [Query.Except]. Added and Changed compare component change ticks of the
// [Query.With] types against this query's watermark, independently of other
// queries. On the first pass, the change filters admit every row; other
// filters still apply. Keep change-detection queries across ticks so their
// watermark is retained.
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
	generation uint64
	matchValid bool
	iterating  bool
	lastTick   uint64
	hasRun     bool
}

// NewQuery creates a query over world.
func NewQuery(world *World) *Query {
	return &Query{world: world}
}

// With adds component types that an entity must have to match. Pass zero
// values as type markers; nil and pointer values cause a panic. With only
// selects matches; entry component access is not limited to these types, use
// [Query.Except] to hide columns.
func (q *Query) With(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: With: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: With: pointer types are not allowed, component types must be non-pointer")
		}
		q.with = append(q.with, typ)
		q.matchValid = false
	}
	return q
}

// Without adds component types that an entity must not have to match. Pass
// zero values as type markers; nil and pointer values cause a panic.
func (q *Query) Without(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: Without: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: Without: pointer types are not allowed, component types must be non-pointer")
		}
		q.without = append(q.without, typ)
		q.matchValid = false
	}
	return q
}

// Except removes component types from the entries' accessible columns: an
// entity that has them still matches, but [Entry.Component] reports false and
// the write methods panic for them. Pass zero values as type markers; nil and
// pointer values cause a panic. Except affects access only; use [Query.Without]
// to exclude entities from matching.
func (q *Query) Except(components ...any) *Query {
	for _, c := range components {
		typ := reflect.TypeOf(c)
		if typ == nil {
			panic("castrum: Except: cannot provide nil type to query, component types must be non-nil")
		}
		if typ.Kind() == reflect.Pointer {
			panic("castrum: Except: pointer types are not allowed, component types must be non-pointer")
		}
		if q.except == nil {
			q.except = make(map[reflect.Type]bool)
		}
		q.except[typ] = true
	}
	return q
}

// Where sets a predicate that an entity must satisfy to match, replacing any
// previous predicate. It runs for each candidate on every pass and can access
// any of the entity's components through [Entry.Component], except types
// excluded with [Query.Except]. Use [Query.With] or [Query.Without] for
// component-presence filters.
func (q *Query) Where(predicate func(e Entry) bool) *Query {
	q.where = predicate
	return q
}

// Added filters matches to entities whose component of one of the [Query.With]
// types was added after the tick of this query's last [Query.Execute] pass.
// At least one With type must implement [TrackChanges]; other With types are ignored by
// the filter, and a With set with no tracked type causes a panic.
// If [Query.Changed] is also set, a row passes when either filter matches.
func (q *Query) Added() *Query {
	q.requireTrackedWith("Added")
	q.added = true
	return q
}

// Changed filters matches to entities whose component of one of the
// [Query.With] types was written after the tick of this query's last
// [Query.Execute] pass; additions count as changes. At least one With type
// must implement [TrackChanges]; other With types are ignored by the filter, and a With set
// with no tracked type causes a panic.
//
// Writes stamp at [World.Tick]. Within one tick a write is visible only to
// queries whose last pass ran at an earlier tick, so run a change-detection
// system after the systems that write the observed components. Multiple writes
// to a component between passes are reported as one match. See [Query.Added]
// for combining change filters.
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
	panic(fmt.Sprintf("castrum: %s: no type in With implements TrackChanges", filter))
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
// starting [World.Tick] as the query's Added/Changed watermark, even when
// stopped early; unvisited matches will not be replayed automatically.
//
// A query cannot be executed recursively; use a separate query for nested
// iteration. Do not spawn or destroy entities, or add or remove components,
// during a pass: such a structural change invalidates the iteration and may
// cause a panic. Collect entities during the pass and apply structural changes
// after it ends. Updating component values through an [Entry] is allowed.
func (q *Query) Execute() iter.Seq[Entry] {
	return func(yield func(Entry) bool) {
		// One active iteration per query: the prefetch scratch is shared.
		if q.iterating {
			panic("castrum: query is already executing; create a separate query for nested iteration")
		}
		q.iterating = true
		defer func() { q.iterating = false }()

		tick := q.world.archetypes.Tick()
		filterChanges := q.added || q.changed

		gen := q.world.archetypes.Generation()
		if !q.matchValid || gen != q.generation {
			q.matches = q.world.archetypes.MatchInto(q.matches, q.with, q.without)
			slices.SortFunc(q.matches, byArchetypeID)
			q.generation = gen
			q.matchValid = true
		}
		q.pass.world = q.world
		q.pass.structVersion = q.world.archetypes.StructVersion()
		q.pass.except = q.except
		checkStructural := func() {
			if q.world.archetypes.StructVersion() != q.pass.structVersion {
				panic("castrum: query iteration invalidated: an entity was created or destroyed, or a component was added or removed, during the pass; collect entities during the pass and apply structural changes after Execute returns")
			}
		}
		stopped := false
	rows:
		for _, archetype := range q.matches {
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
		q.lastTick, q.hasRun = tick, true
	}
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
