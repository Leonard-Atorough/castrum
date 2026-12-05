package benchmark

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

// BenchmarkCollectShapes reports the collector's per-frame floor
// over shape sprites: collect, interpolate, cull, and sort, with no
// asset resolution in the loop.
func BenchmarkCollectShapes(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world, collector := spriteWorld(b, n, true, 1)
			ctx := drawCtx(world)
			if _, _, err := collector.Collect(ctx, 0.5); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				frame, _, err := collector.Collect(ctx, 0.5)
				if err != nil {
					b.Fatal(err)
				}
				sinkI += len(frame.Order)
			}
		})
	}
}

// BenchmarkCollectTextures adds texture sprites: each item resolves
// through the asset loader's warm cache, the realistic per-frame
// path for sprite-heavy scenes.
func BenchmarkCollectTextures(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world, collector := spriteWorld(b, n, false, 1)
			ctx := drawCtx(world)
			if _, _, err := collector.Collect(ctx, 0.5); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				frame, _, err := collector.Collect(ctx, 0.5)
				if err != nil {
					b.Fatal(err)
				}
				sinkI += len(frame.Order)
			}
		})
	}
}

// BenchmarkCollectCulled reports collection when three quarters of
// the sprites sit outside the viewport: off-screen sprites still
// cost collection but never reach the frame.
func BenchmarkCollectCulled(b *testing.B) {
	world, collector := spriteWorld(b, 1000, false, 0.25)
	ctx := drawCtx(world)
	if _, _, err := collector.Collect(ctx, 0.5); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()

	for b.Loop() {
		frame, _, err := collector.Collect(ctx, 0.5)
		if err != nil {
			b.Fatal(err)
		}
		sinkI += len(frame.Order)
	}
}

func BenchmarkCollectMixed(b *testing.B) {
	world, collector := spriteWorld(b, 1000, false, 1)
	for i := range 1000 {
		position := geom.Vector2{X: float64(i%64) * 20, Y: float64(i/64) * 20}
		if _, err := world.NewEntity(
			core.Transform{Position: position},
			sprite.Primitive{Shape: sprite.ShapeCircle, Radii: geom.Vector2{X: 16, Y: 16}},
		); err != nil {
			b.Fatal(err)
		}
		if i%10 == 0 {
			if _, err := world.NewEntity(
				core.Transform{Position: position},
				sprite.Text{Asset: "font.ttf", Text: "Score", TextSize: 16},
			); err != nil {
				b.Fatal(err)
			}
		}
	}
	ctx := drawCtx(world)
	frame, _, err := collector.Collect(ctx, 0.5)
	if err != nil {
		b.Fatal(err)
	}
	if len(frame.Order) != 2100 {
		b.Fatalf("mixed scene has %d visible items, want 2100", len(frame.Order))
	}
	b.ReportAllocs()
	for b.Loop() {
		frame, _, err := collector.Collect(ctx, 0.5)
		if err != nil {
			b.Fatal(err)
		}
		sinkI += len(frame.Order)
	}
}
