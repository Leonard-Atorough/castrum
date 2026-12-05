package ebitrun

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func newTestRenderGame(t *testing.T) (*castrum.Game, *Runner) {
	t.Helper()
	files := newAssetTestFS(t)
	files["fonts/go.ttf"] = &fstest.MapFile{Data: goregular.TTF}
	g := castrum.New(castrum.WithFilesystem(files))
	return g, mustRunner(t, g)
}

func TestRunnerEngineDraw(t *testing.T) {
	g, runner := newTestRenderGame(t)
	for _, visual := range []any{
		sprite.Sprite{Asset: "tex.png"},
		sprite.Sprite{Asset: "sprites.json", Region: "player"},
		sprite.Text{Asset: "fonts/go.ttf", Text: "score", TextSize: 16},
		sprite.Primitive{Shape: sprite.ShapeRect, Rect: geom.Vector2{X: 10, Y: 20}},
		sprite.Primitive{Shape: sprite.ShapeCircle, Radii: geom.Vector2{X: 15, Y: 5}, Style: sprite.Style{Outline: true, StrokeWidth: 2}},
		sprite.Primitive{Shape: sprite.ShapeLine, To: geom.Vector2{X: 30}, Style: sprite.Style{Outline: true, StrokeWidth: 2}},
	} {
		if _, err := g.World().NewEntity(visual, core.Transform{Rotation: math.Pi / 4}); err != nil {
			t.Fatal(err)
		}
	}
	frame, _, err := runner.collector.Collect(g.Context(), 1)
	if err != nil || len(frame.Textures) != 2 || len(frame.Texts) != 1 || len(frame.Shapes) != 3 {
		t.Fatalf("collected frame = %+v, error %v", frame, err)
	}
	if err := runner.engineDraw(g.Context(), ebiten.NewImage(100, 100), 1); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerDefersEngineDrawError(t *testing.T) {
	g, runner := newTestRenderGame(t)
	if _, err := g.World().NewEntity(sprite.Sprite{Asset: "missing.png"}, core.Transform{}); err != nil {
		t.Fatal(err)
	}
	ran := false
	runner.AddDraw(func(*core.Context, *ebiten.Image, float64) error {
		ran = true
		return nil
	})
	runner.Draw(nil)
	if !ran {
		t.Fatal("user draw did not run after engine error")
	}
	if err := runner.Update(); err == nil || !strings.Contains(err.Error(), "engine draw") || !strings.Contains(err.Error(), "missing.png") {
		t.Fatalf("deferred error = %v", err)
	}
}

func TestRendererReportsEachDrawError(t *testing.T) {
	g, runner := newTestRenderGame(t)
	for _, visual := range []any{
		sprite.Sprite{Asset: "tex.png"},
		sprite.Text{Asset: "fonts/go.ttf", Text: "score", TextSize: 16},
	} {
		if _, err := g.World().NewEntity(visual, core.Transform{}); err != nil {
			t.Fatal(err)
		}
	}
	frame, camera, err := runner.collector.Collect(g.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := asset.NewLoader(fstest.MapFS{}, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	renderer := newEngineRenderer(newTextureProvider(empty), newFontProvider(empty))
	err = renderer.Render(&frame, camera, ScreenTarget{Image: ebiten.NewImage(100, 100)})
	if err == nil || !strings.Contains(err.Error(), "tex.png") || !strings.Contains(err.Error(), "fonts/go.ttf") {
		t.Fatalf("draw errors = %v", err)
	}
}

func TestRendererTextureSources(t *testing.T) {
	loader, err := asset.NewLoader(newAssetTestFS(t), asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	renderer := newEngineRenderer(newTextureProvider(loader), nil)
	target := ebiten.NewImage(100, 100)
	for _, rect := range []image.Rectangle{{}, image.Rect(0, 0, 2, 2)} {
		item := render.TextureItem{
			Texture: "tex.png", Rect: rect, Opacity: 1,
			Transform: render.ItemTransform{Scale: geom.Vector2{X: 1, Y: 1}},
		}
		if err := renderer.drawTexture(target, geom.Identity(), item); err != nil {
			t.Fatalf("draw rect %v: %v", rect, err)
		}
	}
	if err := renderer.drawTexture(target, geom.Identity(), render.TextureItem{Texture: "missing.png", Opacity: 1}); err == nil {
		t.Fatal("missing texture should return an error")
	}
}

func TestShapeScreenPath(t *testing.T) {
	model := geom.NewTransformation2D(
		geom.Vector2{X: 20, Y: 10}, math.Pi/2, geom.Vector2{X: -2, Y: 1},
	)
	view := geom.NewTransformation2D(
		geom.Vector2{X: 10, Y: 20}, 0, geom.Vector2{X: 2, Y: 2},
	)
	for _, tc := range []struct {
		name  string
		shape sprite.DrawShape
		want  image.Rectangle
	}{
		{"rectangle", sprite.RectShape{Size: geom.Vector2{X: 4, Y: 2}}, image.Rect(48, 32, 52, 48)},
		{"ellipse", sprite.CircleShape{Radii: geom.Vector2{X: 5, Y: 3}}, image.Rect(44, 20, 56, 60)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, ok := shapeScreenPath(tc.shape, model.Concat(view))
			if !ok {
				t.Fatal("shape was not recognized")
			}
			got := path.Bounds()
			for _, diff := range []int{got.Min.X - tc.want.Min.X, got.Min.Y - tc.want.Min.Y, got.Max.X - tc.want.Max.X, got.Max.Y - tc.want.Max.Y} {
				if diff < -1 || diff > 1 {
					t.Fatalf("bounds = %v, want approximately %v", got, tc.want)
				}
			}
		})
	}
}

func TestShapeScreenPathEllipseCurve(t *testing.T) {
	path, ok := shapeScreenPath(sprite.CircleShape{Radii: geom.Vector2{X: 100, Y: 50}}, geom.Identity())
	if !ok {
		t.Fatal("ellipse was not recognized")
	}
	vertices, _ := path.AppendVerticesAndIndicesForFilling(nil, nil)
	foundDiagonal := false
	for _, vertex := range vertices {
		x, y := float64(vertex.DstX)/100, float64(vertex.DstY)/50
		if radius := math.Hypot(x, y); radius < 0.98 || radius > 1.02 {
			t.Fatalf("ellipse boundary point (%v, %v) has normalized radius %v", vertex.DstX, vertex.DstY, radius)
		}
		foundDiagonal = foundDiagonal || math.Abs(math.Abs(x)-math.Abs(y)) < 0.15
	}
	if len(vertices) < 4 || !foundDiagonal {
		t.Fatal("ellipse has too few boundary points or no diagonal point")
	}
}

func TestRendererShape(t *testing.T) {
	renderer := &EngineRenderer{}
	target := ebiten.NewImage(100, 100)
	for _, shape := range []sprite.DrawShape{
		sprite.RectShape{Size: geom.Vector2{X: 10, Y: 20}},
		sprite.CircleShape{Radii: geom.Vector2{X: 10, Y: 5}},
		sprite.LineShape{From: geom.Vector2{X: -3}, To: geom.Vector2{X: 7, Y: 5}},
	} {
		for _, outline := range []bool{false, true} {
			item := render.ShapeItem{
				Shape: shape, Outline: outline, StrokeWidth: 2, Color: color.White,
				Transform: render.ItemTransform{Pos: geom.Vector2{X: 50, Y: 50}, Rot: math.Pi / 4, Scale: geom.Vector2{X: -2, Y: 1}},
			}
			if err := renderer.drawShape(target, geom.Identity(), 2, item); err != nil {
				t.Fatalf("drawing %T (outline %v): %v", shape, outline, err)
			}
		}
	}
	if err := renderer.drawShape(target, geom.Identity(), 1, render.ShapeItem{}); err == nil {
		t.Fatal("nil shape should return an error")
	}
}
