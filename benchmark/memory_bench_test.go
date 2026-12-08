package benchmark

import (
	"runtime"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
)

// BenchmarkMemoryPerEntity reports cumulative allocated bytes per entity for
// a fixed population with Transform, Ellipse, and the paired PrevTransform.
// The benchmark regression workflow skips it.
func BenchmarkMemoryPerEntity(b *testing.B) {
	const population = 10000
	runtime.GC()
	world := core.NewWorld()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range population {
		if _, err := world.NewEntity(
			core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
			primitive.Ellipse{Radii: geom.Vector2{X: 4, Y: 4}},
		); err != nil {
			b.Fatal(err)
		}
	}
	runtime.ReadMemStats(&after)
	perEntity := float64(after.TotalAlloc-before.TotalAlloc) / population
	b.ReportMetric(perEntity, "bytes/entity")
}
