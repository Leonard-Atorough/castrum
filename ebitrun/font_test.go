package ebitrun

import (
	"bytes"
	"math"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/Leonard-Atorough/castrum/asset"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

func newFontLoader(t *testing.T) *asset.Loader {
	t.Helper()
	loader, err := asset.NewLoader(fstest.MapFS{"fonts/go.ttf": &fstest.MapFile{Data: goregular.TTF}}, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return loader
}

func TestFontProviderFaceCaches(t *testing.T) {
	provider := newFontProvider(worldWithLoader(t, newFontLoader(t)))

	face, err := provider.Face("fonts/go.ttf", 16)
	if err != nil {
		t.Fatalf("face: %v", err)
	}
	again, err := provider.Face("fonts/go.ttf", 16)
	if err != nil {
		t.Fatal(err)
	}
	if face != again {
		t.Error("Face should return the same face for the same font and size")
	}

	other, err := provider.Face("fonts/go.ttf", 24)
	if err != nil {
		t.Fatal(err)
	}
	if other == face {
		t.Error("a different size should resolve a different face")
	}
}

func TestFontProviderInvalidation(t *testing.T) {
	files := fstest.MapFS{"font.ttf": {Data: goregular.TTF}}
	loader, err := asset.NewLoader(files, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	provider := newFontProvider(worldWithLoader(t, loader))
	old, err := provider.Face("font.ttf", 16)
	if err != nil {
		t.Fatal(err)
	}
	oldWidth, _ := text.Measure("WWW", old, 0)
	files["font.ttf"] = &fstest.MapFile{Data: gomono.TTF}
	loader.InvalidatePath("font.ttf")
	fresh, err := provider.Face("font.ttf", 16)
	if err != nil {
		t.Fatal(err)
	}
	newWidth, _ := text.Measure("WWW", fresh, 0)
	if fresh == old || fresh.Source == old.Source || newWidth == oldWidth {
		t.Fatalf("font did not refresh: old width %v, new width %v", oldWidth, newWidth)
	}
	if width, _ := text.Measure("WWW", old, 0); width != oldWidth {
		t.Fatal("previously returned face changed")
	}
}

func TestFontProviderInvalidationDuringLoad(t *testing.T) {
	for _, populateCache := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty cache", true: "populated cache"}[populateCache], func(t *testing.T) {
			files := &blockingAssetFS{
				files:   fstest.MapFS{"font.ttf": &fstest.MapFile{Data: goregular.TTF}},
				started: make(chan struct{}),
				release: make(chan struct{}),
			}
			release := sync.OnceFunc(func() { close(files.release) })
			defer release()
			loader, err := asset.NewLoader(files, asset.LoaderOptions{CachePolicy: asset.CacheBypass})
			if err != nil {
				t.Fatal(err)
			}
			provider := newFontProvider(worldWithLoader(t, loader))
			type result struct {
				face *text.GoTextFace
				err  error
			}
			done := make(chan result, 1)
			go func() {
				face, err := provider.Face("font.ttf", 16)
				done <- result{face, err}
			}()
			select {
			case <-files.started:
			case <-time.After(10 * time.Second):
				t.Fatal("font load did not start")
			}
			files.files["font.ttf"] = &fstest.MapFile{Data: gomono.TTF}
			loader.InvalidatePath("font.ttf")
			var fresh *text.GoTextFace
			if populateCache {
				fresh, err = provider.Face("font.ttf", 16)
				if err != nil {
					t.Fatal(err)
				}
			}
			release()
			select {
			case got := <-done:
				if got.err != nil {
					t.Fatal(got.err)
				}
				source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
				if err != nil {
					t.Fatal(err)
				}
				gotWidth, _ := text.Measure("WWW", got.face, 0)
				wantWidth, _ := text.Measure("WWW", &text.GoTextFace{Source: source, Size: 16}, 0)
				if gotWidth != wantWidth || (populateCache && got.face != fresh) {
					t.Fatalf("in-flight font width = %v, want %v and the cached face when populated", gotWidth, wantWidth)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("font load did not finish")
			}
		})
	}
}

func TestFontProviderMissingFontNamesIt(t *testing.T) {
	provider := newFontProvider(worldWithLoader(t, newFontLoader(t)))
	if _, err := provider.Face("fonts/ghost.ttf", 16); err == nil ||
		!strings.Contains(err.Error(), "fonts/ghost.ttf") {
		t.Errorf("missing font = %v, want an error naming the font", err)
	}
}

func TestMeasureAgreesWithDrawingMetrics(t *testing.T) {
	loader := newFontLoader(t)
	provider := newFontProvider(worldWithLoader(t, loader))
	font, err := loader.Load[asset.FontData]("fonts/go.ttf")
	if err != nil {
		t.Fatalf("load font: %v", err)
	}

	const sample = "score: 123"
	for _, size := range []float64{12, 32} {
		face, err := provider.Face("fonts/go.ttf", size)
		if err != nil {
			t.Fatal(err)
		}
		drawWidth, drawHeight := text.Measure(sample, face, 0)
		width, height := font.Measure(size, sample)
		if math.Abs(width-drawWidth) > 0.5 {
			t.Errorf("Measure(%q, %v): width %v, drawing width %v", sample, size, width, drawWidth)
		}
		if math.Abs(height-drawHeight) > 0.5 {
			t.Errorf("Measure(%q, %v): height %v, drawing height %v", sample, size, height, drawHeight)
		}
	}
}
