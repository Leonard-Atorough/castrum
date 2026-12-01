package core

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

//go:generate go run ./genquery

// queryBase is the shared matching and watermark state of the typed queries
// generated into query_typed_gen.go.
type queryBase struct {
	world         *World
	with          []reflect.Type
	without       []reflect.Type
	added         bool
	changed       bool
	matches       []*ecs.Archetype
	generation    uint64
	matchValid    bool
	iterating     bool
	tick          uint64
	structVersion uint64
	lastTick      uint64
	hasRun        bool
	tickCols      []tickCols
}

// tickCols holds the per-archetype tick columns of one row type.
type tickCols struct {
	added   []uint64
	changed []uint64
}

// beginPass guards against reentrant iteration, captures the pass tick, and
// refreshes the matched archetypes when the world or filters changed.
func (b *queryBase) beginPass() uint64 {
	if b.iterating {
		panic("castrum: query is already executing; create a separate query for nested iteration")
	}
	b.iterating = true
	b.tick = b.world.archetypes.Tick()
	b.structVersion = b.world.archetypes.StructVersion()
	gen := b.world.archetypes.Generation()
	if !b.matchValid || gen != b.generation {
		b.matches = b.world.archetypes.MatchInto(b.matches, b.with, b.without)
		slices.SortFunc(b.matches, byArchetypeID)
		b.generation = gen
		b.matchValid = true
	}
	return b.tick
}

func (b *queryBase) endPass() { b.iterating = false }

// checkStructural panics when a structural change happened during the pass.
func (b *queryBase) checkStructural() {
	if b.world.archetypes.StructVersion() != b.structVersion {
		panic("castrum: query iteration invalidated: an entity was created or destroyed, or a component was added or removed, during the pass; collect entities during the pass and apply structural changes after Execute returns")
	}
}

// finishPass records the pass tick as the Added/Changed watermark.
func (b *queryBase) finishPass(tick uint64) { b.lastTick, b.hasRun = tick, true }

func (b *queryBase) addExclude(t reflect.Type) {
	if t.Kind() == reflect.Pointer {
		panic("castrum: Exclude: pointer types are not allowed, component types must be non-pointer")
	}
	b.without = append(b.without, t)
	b.matchValid = false
}

func (b *queryBase) requireTracked(filter string) {
	for _, t := range b.with {
		if tracksChanges(t) {
			return
		}
	}
	panic(fmt.Sprintf("castrum: %s: no component type in the query implements TrackChanges", filter))
}

// rowMatchesChange reports whether the row passes the Added/Changed filters,
// given the per-archetype tick columns.
func (b *queryBase) rowMatchesChange(index int, cols []tickCols) bool {
	if !b.hasRun {
		return true
	}
	for _, c := range cols {
		if b.added && c.added != nil && c.added[index] > b.lastTick {
			return true
		}
		if b.changed && c.changed != nil && c.changed[index] > b.lastTick {
			return true
		}
	}
	return false
}
