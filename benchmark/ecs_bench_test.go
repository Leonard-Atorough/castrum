package benchmark

import (
	"strconv"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	spr "github.com/Leonard-Atorough/castrum/sprite"
)

// benchSizes are the population sizes the go-ecs-benchmark suite
// reports against.
var benchSizes = []int{100, 1000, 10000}

func BenchmarkSpawnEntity(b *testing.B) {
	world := core.NewWorld()
	b.ReportAllocs()

	for b.Loop() {
		world.NewEntity(core.Transform{Position: geom.Vector2{X: 1, Y: 2}})
	}
}

// BenchmarkSpawnEntityThreeComponents spawns a Transform, Ellipse, and marker.
// The world also adds a PrevTransform.
func BenchmarkSpawnEntityThreeComponents(b *testing.B) {
	world := core.NewWorld()
	b.ReportAllocs()

	for b.Loop() {
		world.NewEntity(
			core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
			primitive.Ellipse{Radii: geom.Vector2{X: 4, Y: 4}},
			benchTag{},
		)
	}
}

// BenchmarkSpawnEntitiesBatch spawns 100 entities per operation.
func BenchmarkSpawnEntitiesBatch(b *testing.B) {
	world := core.NewWorld()
	b.ReportAllocs()

	for b.Loop() {
		world.NewEntities(100, core.Transform{Position: geom.Vector2{X: 1, Y: 2}})
	}
}

// BenchmarkDestroyEntity reports the cost of one entity leaving the
// world. The pool refills between timings so the measured work is
// destruction alone.
func BenchmarkDestroyEntity(b *testing.B) {
	world := core.NewWorld()
	pool := make([]core.Entity, 0, 10000)
	next := 0
	refill := func() {
		pool = pool[:0]
		next = 0
		for range cap(pool) {
			pool = append(pool, world.NewEntity(core.Transform{}))
		}
	}
	refill()
	b.ReportAllocs()

	for b.Loop() {
		if next >= len(pool) {
			b.StopTimer()
			refill()
			b.StartTimer()
		}
		world.DestroyEntity(pool[next])
		next++
	}
}

func BenchmarkComponentRead(b *testing.B) {
	world := core.NewWorld()
	pool := make([]core.Entity, 0, 10000)
	for range 10000 {
		pool = append(pool, world.NewEntity(core.Transform{Position: geom.Vector2{X: 3, Y: 4}}))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		t, _ := pool[i%len(pool)].Component[core.Transform](world)
		sinkF += t.Position.X
	}
}

// BenchmarkComponentAddRemove measures a pair of archetype migrations.
func BenchmarkComponentAddRemove(b *testing.B) {
	world := core.NewWorld()
	e := world.NewEntity(core.Transform{})
	b.ReportAllocs()

	for b.Loop() {
		e.AddComponent(world, spr.Sprite{})
		e.RemoveComponent[spr.Sprite](world)
	}
}

type benchTracked struct{ Value float64 }

func (benchTracked) TrackChanges() {}

// BenchmarkSpawnEntityTrackedComponent reports the cost of one entity
// entering the world with one tracked component. Compare against
// BenchmarkSpawnEntity for the untracked cost.
func BenchmarkSpawnEntityTrackedComponent(b *testing.B) {
	world := core.NewWorld()
	b.ReportAllocs()

	for b.Loop() {
		world.NewEntity(benchTracked{Value: 1})
	}
}

func BenchmarkComponentSetTracked(b *testing.B) {
	world := core.NewWorld()
	e := world.NewEntity(benchTracked{})
	b.ReportAllocs()

	for b.Loop() {
		e.SetComponent(world, benchTracked{Value: float64(sinkI)})
	}
}

func intName(n int) string {
	return strconv.Itoa(n)
}
