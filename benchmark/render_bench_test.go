package benchmark

import (
	"image/color"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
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

func BenchmarkCollectShapeVariants(b *testing.B) {
	for _, tc := range []struct {
		name   string
		kind   string
		colors bool
		culled bool
	}{
		{name: "rectangles", kind: "rectangle"},
		{name: "ellipses", kind: "ellipse"},
		{name: "lines", kind: "line"},
		{name: "mixed", kind: "mixed"},
		{name: "colored", kind: "mixed", colors: true},
		{name: "mostly-culled", kind: "mixed", culled: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			world, collector := spriteWorld(b, 0, true, 1)
			tint := color.RGBA{R: 32, G: 64, B: 96, A: 128}
			for i := range 1000 {
				style := sprite.Style{Layer: uint8(i % 3), SortOrder: int8(i % 5)}
				if tc.colors {
					style.Color = &tint
				}
				position := geom.Vector2{X: float64(i%64) * 20, Y: float64(i/64) * 20}
				if tc.culled && i%4 != 0 {
					position.X += 10000
				}
				kind := tc.kind
				if kind == "mixed" {
					kind = []string{"rectangle", "ellipse", "line"}[i%3]
				}
				var visual any
				switch kind {
				case "rectangle":
					visual = primitive.Rectangle{Size: geom.Vector2{X: 32, Y: 32}, Style: style}
				case "ellipse":
					visual = primitive.Ellipse{Radii: geom.Vector2{X: 16, Y: 16}, Style: style}
				case "line":
					visual = primitive.Line{From: geom.Vector2{X: -16}, To: geom.Vector2{X: 16}, Style: style}
				}
				if _, err := world.NewEntity(core.Transform{Position: position}, visual); err != nil {
					b.Fatal(err)
				}
			}
			ctx := drawCtx(world)
			frame, _, err := collector.Collect(ctx, 0.5)
			if err != nil {
				b.Fatal(err)
			}
			want := 1000
			if tc.culled {
				want = 250
			}
			if len(frame.Order) != want {
				b.Fatalf("visible shapes = %d, want %d", len(frame.Order), want)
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

// BenchmarkCollectCulled measures collection with sprites spread beyond the
// viewport. Off-screen sprites are considered but do not reach the frame.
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
			primitive.Ellipse{Radii: geom.Vector2{X: 16, Y: 16}},
		); err != nil {
			b.Fatal(err)
		}
		if i%10 == 0 {
			if _, err := world.NewEntity(
				core.Transform{Position: position},
				text.Text{Font: "font.ttf", Content: "Score", Size: 16},
			); err != nil {
				b.Fatal(err)
			}
		}
	}
	ctx := drawCtx(world)
	if err := text.TextLayoutSystem(ctx); err != nil {
		b.Fatal(err)
	}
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

// BenchmarkCollectInterpolation measures collection when every sprite's
// previous and current world transforms differ, exercising the full
// decompose-lerp-recompose interpolation path at alpha 0.5.
func BenchmarkCollectInterpolation(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(intName(n), func(b *testing.B) {
			world, collector := spriteWorld(b, n, false, 1)
			ctx := drawCtx(world)
			moving := core.NewQuery1[core.Transform](world)
			for e, row := range moving.Execute() {
				row.A.Position.X += 10
				row.A.Rotation += 0.5
				row.A.Scale = geom.Vector2{X: 1.5, Y: 1.5}
				if err := e.SetComponent(world, *row.A); err != nil {
					b.Fatal(err)
				}
			}
			if err := core.UpdateGlobalTransformSystem()(ctx); err != nil {
				b.Fatal(err)
			}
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
