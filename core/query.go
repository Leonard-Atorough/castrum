package core

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"github.com/Leonard-Atorough/castrum/internal/ecs"
)

//go:generate go run ./genquery

// queryBase is the shared matching and watermark state of the typed queries
// generated into query_gen.go.
type queryBase struct {
	world              *World
	with               []reflect.Type
	without            []reflect.Type
	added              bool
	changed            bool
	matches            []*ecs.Archetype
	lastContentVersion []uint64
	passContentVersion []uint64
	matchValid         bool
	iterating          bool
	tick               uint64
	lastTick           uint64
	prevTick           uint64
	prevHasRun         bool
	hasRun             bool
	tickCols           []tickCols

	lastStoreGeneration   uint64
	lastServiceGeneration uint64
}

type tickCols struct {
	added   []uint64
	changed []uint64
}

func (b *queryBase) ArchetypeStoreVersion() uint64 {
	return b.lastStoreGeneration
}

func (b *queryBase) HasChangeFilters() bool {
	return b.added || b.changed
}

func (b *queryBase) beginPass() uint64 {
	if b.iterating {
		panic("castrum: query is already executing; create a separate query for nested iteration")
	}
	b.iterating = true
	b.tick = b.world.archetypes.Tick()
	b.lastServiceGeneration = b.world.archetypes.ServiceGeneration()
	gen := b.world.archetypes.StoreGeneration()
	if !b.matchValid || gen != b.lastStoreGeneration {
		b.matches = b.world.archetypes.MatchInto(b.matches, b.with, b.without)
		slices.SortFunc(b.matches, byArchetypeID)
		b.lastStoreGeneration = gen
		b.matchValid = true
		b.lastContentVersion = make([]uint64, len(b.matches))
		b.passContentVersion = make([]uint64, len(b.matches))
	}
	// Capture versions before callbacks so later-tick writes remain visible
	// to the next pass.
	if b.HasChangeFilters() {
		for i, a := range b.matches {
			b.passContentVersion[i] = a.ContentVersion()
		}
	}
	return b.tick
}

func (b *queryBase) endPass() { b.iterating = false }

func (b *queryBase) finishPass() {
	if b.HasChangeFilters() {
		b.lastContentVersion, b.passContentVersion = b.passContentVersion, b.lastContentVersion
	}
	b.prevTick, b.prevHasRun = b.lastTick, b.hasRun
	b.lastTick, b.hasRun = b.tick, true
}

// rewindPass rolls the watermark back to before the most recent completed
// pass, so the next pass re-admits the rows that pass matched. It restores
// the pass that came before, including never having run.
func (b *queryBase) rewindPass() {
	if !b.hasRun {
		return
	}
	b.lastTick, b.hasRun = b.prevTick, b.prevHasRun
	if b.HasChangeFilters() {
		b.lastContentVersion, b.passContentVersion = b.passContentVersion, b.lastContentVersion
	}
}

func (b *queryBase) checkStructural() {
	if b.world.archetypes.ServiceGeneration() != b.lastServiceGeneration {
		panic("castrum: query iteration invalidated: an entity was created or destroyed, or a component was added or removed, during the pass; collect entities during the pass and apply structural changes after Execute returns")
	}
}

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

func (b *queryBase) skipUnchanged(archIndex int) bool {
	if !b.hasRun || !(b.HasChangeFilters()) {
		return false
	}
	return b.matches[archIndex].ContentVersion() == b.lastContentVersion[archIndex]
}

func byArchetypeID(a, b *ecs.Archetype) int {
	return cmp.Compare(a.ID(), b.ID())
}
