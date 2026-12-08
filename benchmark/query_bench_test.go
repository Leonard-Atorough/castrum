package benchmark

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	spr "github.com/Leonard-Atorough/castrum/sprite"
)

// benchPos and benchVel mirror the component shape used by the community
// go-ecs-benchmarks suite (two float64 fields each), so BenchmarkQueryPosVel
// numbers line up against other libraries.
type benchPos struct{ X, Y float64 }
type benchVel struct{ X, Y float64 }

// BenchmarkQueryPosVel is the community-standard query benchmark: N entities
// with Position and Velocity; iterate all [Pos, Vel] and add Vel to Pos.
// One warm-up pass runs before timing, as in go-ecs-benchmarks.
func BenchmarkQueryPosVel(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(benchPos{X: 1, Y: 1}, benchVel{X: 2, Y: 2}); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery2[benchPos, benchVel](world)
			for range query.Execute() { // warm-up, excluded from timing
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, row := range query.Execute() {
					row.A.X += row.B.X
					row.A.Y += row.B.Y
				}
			}
		})
	}
}

func BenchmarkQuery1(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(core.Transform{Position: geom.Vector2{X: 1, Y: 1}}); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery1[core.Transform](world)
			for range query.Execute() { // warm-up, excluded from timing
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, row := range query.Execute() {
					sinkF += row.A.Position.X
				}
			}
		})
	}
}

// BenchmarkQueryWhere evaluates a predicate for 500 matching candidates among
// 1,000 entities. Every candidate passes the predicate.
func BenchmarkQueryWhere(b *testing.B) {
	world := core.NewWorld()
	for i := range 1000 {
		components := []any{
			core.Transform{Position: geom.Vector2{X: 1, Y: 1}},
			spr.Sprite{},
		}
		if i%2 == 0 {
			components = append(components,
				primitive.Ellipse{Radii: geom.Vector2{X: 1, Y: 1}})
		}
		if _, err := world.NewEntity(components...); err != nil {
			b.Fatal(err)
		}
	}
	query := core.NewQuery3[core.Transform, spr.Sprite, primitive.Ellipse](world).Where(func(_ core.Entity, _ *core.Transform, _ *spr.Sprite, e *primitive.Ellipse) bool {
		return e.Radii.X > 0
	})
	matched := 0
	for range query.Execute() {
		matched++
	}
	if matched != 500 {
		b.Fatalf("query matched %d entities, want 500", matched)
	}
	b.ReportAllocs()

	for b.Loop() {
		for _, row := range query.Execute() {
			sinkF += row.A.Position.X
		}
	}
}

// BenchmarkQueryConstruct reports the cost of building a query and
// running its first iteration, the engine's per-system lazy setup.
func BenchmarkQueryConstruct(b *testing.B) {
	world := core.NewWorld()
	for range 1000 {
		if _, err := world.NewEntity(core.Transform{}, spr.Sprite{}); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()

	for b.Loop() {
		query := core.NewQuery2[core.Transform, spr.Sprite](world)
		for e := range query.Execute() {
			sinkEnt = e.ID()
		}
	}
}

func BenchmarkTypedQuery2(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					primitive.Ellipse{Radii: geom.Vector2{X: 2, Y: 2}},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery2[core.Transform, primitive.Ellipse](world)
			for range query.Execute() { // warm-up, excluded from timing
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, row := range query.Execute() {
					sinkF += row.A.Position.X + row.B.Radii.X
				}
			}
		})
	}
}

// BenchmarkTypedQuery2Write writes one component per row and stamps changes.
func BenchmarkTypedQuery2Write(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					primitive.Ellipse{Radii: geom.Vector2{X: 2, Y: 2}},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery2[core.Transform, primitive.Ellipse](world)
			for range query.Execute() { // warm-up, excluded from timing
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, row := range query.Execute() {
					row.A.Position.X += row.B.Radii.X
					row.MarkChanged()
				}
			}
		})
	}
}

func BenchmarkTypedQuery3(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					primitive.Ellipse{Radii: geom.Vector2{X: 2, Y: 2}},
					benchTag{},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery3[core.Transform, primitive.Ellipse, benchTag](world)
			for range query.Execute() { // warm-up, excluded from timing
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, row := range query.Execute() {
					sinkF += row.A.Position.X + row.B.Radii.X
				}
			}
		})
	}
}

// BenchmarkQueryChanged measures a Changed query with no writes. The first
// timed pass visits all rows; later passes skip the unchanged archetype.
func BenchmarkQueryChanged(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(benchTracked{Value: 1}); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery1[benchTracked](world).Changed()
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for range query.Execute() {
					sinkI++
				}
			}
		})
	}
}

// BenchmarkQueryChangedWithWrite reports one fixed tick that writes one
// tracked component and then runs the Changed-filtered pass, so the pass
// both scans and matches.
func BenchmarkQueryChangedWithWrite(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			pool := make([]core.Entity, 0, n)
			for range n {
				e, err := world.NewEntity(benchTracked{Value: 1})
				if err != nil {
					b.Fatal(err)
				}
				pool = append(pool, e)
			}
			query := core.NewQuery1[benchTracked](world).Changed()
			for range query.Execute() {
				sinkI++
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				world.AdvanceTick()
				if err := pool[i%n].SetComponent(world, benchTracked{Value: float64(i)}); err != nil {
					b.Fatal(err)
				}
				for range query.Execute() {
					sinkI++
				}
			}
		})
	}
}
