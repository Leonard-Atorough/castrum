package ebitrun

import (
	"image"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/text"
	"github.com/Leonard-Atorough/castrum/visual"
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
		text.Text{Font: "fonts/go.ttf", Content: "score\nready", Size: 16},
		text.Text{Font: "fonts/go.ttf", Content: "hello world", Size: 16, TextLayout: text.TextLayout{Wrap: text.WrapWord, MaxWidth: 1}},
		primitive.Rectangle{Size: geom.Vector2{X: 10, Y: 20}, Style: sprite.Style{Blend: visual.BlendScreen}},
		primitive.Rectangle{Size: geom.Vector2{X: 10, Y: 20}, Style: sprite.Style{Outline: true, StrokeWidth: 2}},
		primitive.Ellipse{Radii: geom.Vector2{X: 15, Y: 5}, Style: sprite.Style{Outline: true, StrokeWidth: 2}},
		primitive.Ellipse{Radii: geom.Vector2{X: 15, Y: 5}},
		primitive.Line{To: geom.Vector2{X: 30}, Style: sprite.Style{
			Outline: true, StrokeWidth: 2, Blend: visual.BlendAdditive,
		}},
	} {
		if _, err := g.World().NewEntity(visual, core.Transform{Rotation: math.Pi / 4}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Advance(0); err != nil {
		t.Fatal(err)
	}
	frame, _, err := runner.collector.Collect(g.Context(), 1)
	if err != nil || len(frame.Textures) != 2 || len(frame.Texts) != 2 ||
		len(frame.Rectangles) != 2 || len(frame.Ellipses) != 2 || len(frame.Lines) != 1 {
		t.Fatalf("collected frame = %+v, error %v", frame, err)
	}
	seen := map[string]string{"score": "ready", "hello": "world"}
	for _, item := range frame.Texts {
		lines := item.Lines
		if len(lines) != 2 || seen[lines[0].Text] != lines[1].Text || lines[1].Offset.Y <= lines[0].Offset.Y {
			t.Fatalf("collected text lines = %+v", lines)
		}
		delete(seen, lines[0].Text)
	}
	if len(seen) != 0 {
		t.Fatalf("missing text blocks: %v", seen)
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
		text.Text{Font: "fonts/go.ttf", Content: "score", Size: 16},
	} {
		if _, err := g.World().NewEntity(visual, core.Transform{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Advance(0); err != nil {
		t.Fatal(err)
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
			Transformation: geom.NewTransformation2D(geom.Vector2{}, 0, geom.Vector2{X: 1, Y: 1}),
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
		name string
		size geom.Vector2
		want image.Rectangle
	}{
		{"rectangle", geom.Vector2{X: 4, Y: 2}, image.Rect(48, 32, 52, 48)},
		{"ellipse", geom.Vector2{X: 5, Y: 3}, image.Rect(44, 20, 56, 60)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := rectangleScreenPath(tc.size, model.Concat(view))
			if tc.name == "ellipse" {
				path = ellipseScreenPath(tc.size, model.Concat(view))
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
	path := ellipseScreenPath(geom.Vector2{X: 100, Y: 50}, geom.Identity())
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

func TestMapBlend(t *testing.T) {
	tests := []struct {
		name  string
		input visual.Blend
		want  ebiten.Blend
	}{
		{"normal", visual.BlendNormal, ebiten.BlendSourceOver},
		{"additive", visual.BlendAdditive, ebiten.BlendLighter},
		{"screen", visual.BlendScreen, ebiten.Blend{
			BlendFactorSourceRGB:        ebiten.BlendFactorOne,
			BlendFactorSourceAlpha:      ebiten.BlendFactorOne,
			BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceColor,
			BlendFactorDestinationAlpha: ebiten.BlendFactorOneMinusSourceAlpha,
			BlendOperationRGB:           ebiten.BlendOperationAdd,
			BlendOperationAlpha:         ebiten.BlendOperationAdd,
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mapBlend(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("mapBlend(%v) = %+v, want %+v", tc.input, got, tc.want)
			}
		})
	}
	if _, err := mapBlend(visual.Blend(99)); err == nil {
		t.Fatal("invalid blend mode accepted")
	}
}
