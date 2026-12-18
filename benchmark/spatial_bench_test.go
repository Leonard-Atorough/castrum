package benchmark

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/internal/ecs"
	"github.com/Leonard-Atorough/castrum/internal/spatial"
)

func BenchmarkGridMoveLargeEntries(b *testing.B) {
	const n = 32
	grid, err := spatial.NewGrid(50)
	if err != nil {
		b.Fatal(err)
	}
	bounds := make([]geom.Rect, n)
	for i := range bounds {
		x := float64(i%8) * 5000
		y := float64(i/8) * 5000
		bounds[i] = geom.Rect{Min: geom.Vector2{X: x, Y: y}, Max: geom.Vector2{X: x + 3100, Y: y + 3100}}
		if err := grid.Update(spatialEntity(i), bounds[i]); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		// Shift one cell right each iteration so the cell range changes.
		nb := bounds[i%n]
		nb.Min.X += 50
		nb.Max.X += 50
		bounds[i%n] = nb
		if err := grid.Update(spatialEntity(i%n), nb); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGridMoveSmallEntries(b *testing.B) {
	const n = 1000
	grid, err := spatial.NewGrid(50)
	if err != nil {
		b.Fatal(err)
	}
	bounds := make([]geom.Rect, n)
	for i := range bounds {
		x := float64(i%32) * 100
		y := float64(i/32) * 100
		bounds[i] = geom.Rect{Min: geom.Vector2{X: x, Y: y}, Max: geom.Vector2{X: x + 10, Y: y + 10}}
		if err := grid.Update(spatialEntity(i), bounds[i]); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		nb := bounds[i%n]
		nb.Min.X += 50
		nb.Max.X += 50
		bounds[i%n] = nb
		if err := grid.Update(spatialEntity(i%n), nb); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRaycastLongSegment(b *testing.B) {
	world, _ := colliderWorld(b, 1000)
	queries, err := world.Resource[*collision.Queries]()
	if err != nil {
		b.Fatal(err)
	}
	system := collision.NewSystem()
	ctx := drawCtx(world)
	for range 3 {
		world.AdvanceTick()
		ctx.Tick++
		if err := system(ctx); err != nil {
			b.Fatal(err)
		}
	}
	segment := geom.Segment{
		Start: geom.Vector2{X: -100000, Y: -100000},
		End:   geom.Vector2{X: 100000, Y: 100000},
	}
	filter := collision.RaycastFilter{Mask: 1}
	b.ReportAllocs()

	for b.Loop() {
		queries.Raycast(segment, filter)
	}
}

func BenchmarkRaycastShortSegment(b *testing.B) {
	world, _ := colliderWorld(b, 1000)
	queries, err := world.Resource[*collision.Queries]()
	if err != nil {
		b.Fatal(err)
	}
	system := collision.NewSystem()
	ctx := drawCtx(world)
	for range 3 {
		world.AdvanceTick()
		ctx.Tick++
		if err := system(ctx); err != nil {
			b.Fatal(err)
		}
	}
	segment := geom.Segment{
		Start: geom.Vector2{X: 0, Y: 0},
		End:   geom.Vector2{X: 500, Y: 500},
	}
	filter := collision.RaycastFilter{Mask: 1}
	b.ReportAllocs()

	for b.Loop() {
		queries.Raycast(segment, filter)
	}
}

func spatialEntity(i int) ecs.EntityID { return ecs.EntityID(i + 1) }
