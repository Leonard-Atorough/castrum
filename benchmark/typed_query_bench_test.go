package benchmark

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	spr "github.com/Leonard-Atorough/castrum/sprite"
)

// BenchmarkTypedQuery2 iterates a typed two-component query over n entities,
// reading both components per row. Pairs with BenchmarkQuery2; keep the workloads identical.
func BenchmarkTypedQuery2(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					spr.Primitive{Shape: spr.ShapeCircle, Radii: geom.Vector2{X: 2, Y: 2}},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery2[core.Transform, spr.Primitive](world)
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

// BenchmarkTypedQuery2Write iterates a typed two-component query, writing one
// component per row and stamping it. Pairs with BenchmarkQuery2Write; keep the workloads identical.
func BenchmarkTypedQuery2Write(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					spr.Primitive{Shape: spr.ShapeCircle, Radii: geom.Vector2{X: 2, Y: 2}},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery2[core.Transform, spr.Primitive](world)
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

// BenchmarkQuery2Write is the dynamic-query counterpart of
// BenchmarkTypedQuery2Write.
func BenchmarkQuery2Write(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					spr.Primitive{Shape: spr.ShapeCircle, Radii: geom.Vector2{X: 2, Y: 2}},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery(world).Require(core.Transform{}, spr.Primitive{})
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for e := range query.Execute() {
					p, _ := e.Component[spr.Primitive]()
					e.ComponentPtr[core.Transform]().Position.X += p.Radii.X
				}
			}
		})
	}
}

// BenchmarkTypedQuery3 iterates a typed three-component query over n entities.
// Pairs with BenchmarkQuery3; keep the workloads identical.
func BenchmarkTypedQuery3(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world := core.NewWorld()
			for range n {
				if _, err := world.NewEntity(
					core.Transform{Position: geom.Vector2{X: 1, Y: 2}},
					spr.Primitive{Shape: spr.ShapeCircle, Radii: geom.Vector2{X: 2, Y: 2}},
					benchTag{},
				); err != nil {
					b.Fatal(err)
				}
			}
			query := core.NewQuery3[core.Transform, spr.Primitive, benchTag](world)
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
