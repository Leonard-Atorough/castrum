package ebitrun

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
)

func newAssetTestFS(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"tex.png":      &fstest.MapFile{Data: testTexturePNG(t, 4)},
		"sprites.json": &fstest.MapFile{Data: []byte(`{"texture":"./tex.png","regions":{"player":{"x":0,"y":0,"w":2,"h":2},"enemy":{"x":2,"y":2,"w":2,"h":2}}}`)},
	}
}

type blockingAssetFS struct {
	files   fstest.MapFS
	started chan struct{}
	release chan struct{}
	blocked atomic.Bool
}

func (b *blockingAssetFS) Open(name string) (fs.File, error) {
	file, err := b.files.Open(name)
	if err != nil {
		return nil, err
	}
	if !b.blocked.Swap(true) {
		close(b.started)
		<-b.release
	}
	return file, nil
}

func testTexturePNG(t *testing.T, width int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, width))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNewWiresConfiguredFilesystem(t *testing.T) {
	fs := newAssetTestFS(t)
	g := castrum.New(castrum.WithFilesystem(fs))
	mustRunner(t, g)

	loader, err := g.World().Resource[*asset.Loader]()
	if err != nil {
		t.Fatalf("Resource[*asset.Loader]: %v", err)
	}
	provider, err := g.World().Resource[*TextureProvider]()
	if err != nil {
		t.Fatalf("Resource[*TextureProvider]: %v", err)
	}
	if got, err := resolveLoader(provider.world); err != nil || got != loader {
		t.Fatalf("provider does not resolve the game loader: %v, %v", got, err)
	}
	if _, err := loader.Load[asset.TextureData]("tex.png"); err != nil {
		t.Fatalf("Load through the wired filesystem: %v", err)
	}
	if _, err := loader.Load[asset.TextureData]("missing.png"); err == nil {
		t.Fatal("Load of a file outside the wired filesystem should error")
	}
}

func TestTextureProviderInvalidation(t *testing.T) {
	files := fstest.MapFS{"tex.png": {Data: testTexturePNG(t, 4)}}
	loader, err := asset.NewLoader(files, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	provider := newTextureProvider(worldWithLoader(t, loader))
	old, err := provider.Texture("tex.png")
	if err != nil {
		t.Fatal(err)
	}
	rect := image.Rect(0, 0, 2, 2)
	oldSub, err := provider.SubImageRect("tex.png", rect)
	if err != nil {
		t.Fatal(err)
	}
	files["tex.png"] = &fstest.MapFile{Data: testTexturePNG(t, 8)}
	loader.InvalidateAll()
	fresh, err := provider.Texture("tex.png")
	if err != nil {
		t.Fatal(err)
	}
	freshSub, err := provider.SubImageRect("tex.png", rect)
	if err != nil {
		t.Fatal(err)
	}
	if fresh == old || fresh.Bounds() != image.Rect(0, 0, 8, 8) || freshSub == oldSub {
		t.Fatalf("stale texture or subimage: old=%v new=%v", old.Bounds(), fresh.Bounds())
	}
	if old.Bounds() != image.Rect(0, 0, 4, 4) || oldSub.Bounds() != rect {
		t.Fatal("invalidation changed previously returned images")
	}
	if _, err := provider.SubImageRect("tex.png", image.Rect(6, 6, 8, 8)); err != nil {
		t.Fatalf("region in new texture: %v", err)
	}
}

func TestTextureProviderInvalidationDuringLoad(t *testing.T) {
	for _, populateCache := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty cache", true: "populated cache"}[populateCache], func(t *testing.T) {
			files := &blockingAssetFS{
				files:   fstest.MapFS{"tex.png": &fstest.MapFile{Data: testTexturePNG(t, 4)}},
				started: make(chan struct{}),
				release: make(chan struct{}),
			}
			release := sync.OnceFunc(func() { close(files.release) })
			defer release()
			loader, err := asset.NewLoader(files, asset.LoaderOptions{CachePolicy: asset.CacheBypass})
			if err != nil {
				t.Fatal(err)
			}
			provider := newTextureProvider(worldWithLoader(t, loader))
			type result struct {
				image *ebiten.Image
				err   error
			}
			done := make(chan result, 1)
			go func() {
				img, err := provider.Texture("tex.png")
				done <- result{img, err}
			}()
			select {
			case <-files.started:
			case <-time.After(10 * time.Second):
				t.Fatal("texture load did not start")
			}
			files.files["tex.png"] = &fstest.MapFile{Data: testTexturePNG(t, 8)}
			loader.InvalidatePath("tex.png")
			var fresh *ebiten.Image
			if populateCache {
				fresh, err = provider.Texture("tex.png")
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
				if got.image.Bounds() != image.Rect(0, 0, 8, 8) || (populateCache && got.image != fresh) {
					t.Fatalf("in-flight texture bounds = %v; want the new image and the cached image when populated", got.image.Bounds())
				}
			case <-time.After(10 * time.Second):
				t.Fatal("texture load did not finish")
			}
		})
	}
}

func TestTextureResolvesAndCaches(t *testing.T) {
	g := castrum.New(castrum.WithFilesystem(newAssetTestFS(t)))
	mustRunner(t, g)
	provider, err := g.World().Resource[*TextureProvider]()
	if err != nil {
		t.Fatalf("Resource[*TextureProvider]: %v", err)
	}

	texture, err := provider.Texture("tex.png")
	if err != nil {
		t.Fatalf("Texture: %v", err)
	}
	if texture.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Errorf("bounds = %v, want the full 4x4 texture", texture.Bounds())
	}

	again, err := provider.Texture("tex.png")
	if err != nil {
		t.Fatalf("Texture repeat: %v", err)
	}
	if again != texture {
		t.Fatal("Texture must return the same image on repeat calls")
	}

	_, err = provider.Texture("missing.png")
	if err == nil || !strings.Contains(err.Error(), "missing.png") {
		t.Errorf("unknown texture error = %v, want it to name the path", err)
	}
}

func TestSubImageRectResolvesCachesAndValidates(t *testing.T) {
	g, _ := newTestRenderGame(t)
	provider, err := g.World().Resource[*TextureProvider]()
	if err != nil {
		t.Fatalf("Resource[*TextureProvider]: %v", err)
	}

	player := image.Rect(0, 0, 2, 2)
	sub, err := provider.SubImageRect("tex.png", player)
	if err != nil {
		t.Fatalf("SubImageRect: %v", err)
	}
	if sub.Bounds() != player {
		t.Errorf("bounds = %v, want %v", sub.Bounds(), player)
	}

	// The atlas-named path resolves regions through the same cache.
	named, err := provider.SubImage(asset.FileSheet("./sprites.json"), "player")
	if err != nil {
		t.Fatalf("SubImage: %v", err)
	}
	if named != sub {
		t.Fatal("SubImage and SubImageRect must share the cached subimage")
	}
	enemy := image.Rect(2, 2, 4, 4)
	other, err := provider.SubImageRect("tex.png", enemy)
	if err != nil {
		t.Fatalf("SubImageRect second rect: %v", err)
	}

	if other == sub || other.Bounds() != enemy {
		t.Fatal("distinct rects must resolve to distinct subimages with their own bounds")
	}

	_, err = provider.SubImageRect("tex.png", image.Rect(1, 1, 1, 1))
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty rect error = %v, want it to say empty", err)
	}
	_, err = provider.SubImageRect("tex.png", image.Rect(3, 3, 6, 6))
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("out-of-bounds rect error = %v, want it to say outside", err)
	}
	_, err = provider.SubImage(asset.FileSheet("sprites.json"), "boss")
	if err == nil || !strings.Contains(err.Error(), "boss") {
		t.Errorf("unknown region error = %v, want it to name the region", err)
	}
	_, err = provider.SubImage(asset.FileSheet("other.json"), "player")
	if err == nil || !strings.Contains(err.Error(), "other") {
		t.Errorf("unknown atlas error = %v, want it to name the atlas", err)
	}
}

func TestTextureProviderMemorySheet(t *testing.T) {
	loader, err := asset.NewLoader(newAssetTestFS(t), asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	provider := newTextureProvider(worldWithLoader(t, loader))
	sheet, err := asset.NewSheet("./tex.png", map[string]asset.SheetRegion{"player": {W: 2, H: 2}})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := provider.SubImage(asset.MemorySheet(sheet), "player")
	if err != nil || sub.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("memory sheet: %v, %v", sub, err)
	}
	named, err := provider.SubImage(asset.FileSheet("sprites.json"), "player")
	if err != nil || named != sub {
		t.Fatalf("default file and memory references did not share their subimage: %v", err)
	}
}
func TestTextureProviderConcurrentMissesKeepTheLockAvailable(t *testing.T) {
	g, _ := newTestRenderGame(t)
	provider, err := g.World().Resource[*TextureProvider]()
	if err != nil {
		t.Fatalf("Resource[*TextureProvider]: %v", err)
	}

	rect := image.Rect(0, 0, 2, 2)
	const workers = 8
	done := make(chan struct{})
	go func() {
		var group sync.WaitGroup
		for range workers {
			group.Add(1)
			go func() {
				defer group.Done()
				for range 100 {
					if _, err := provider.Texture("tex.png"); err != nil {
						t.Error(err)
						return
					}
					if _, err := provider.SubImageRect("tex.png", rect); err != nil {
						t.Error(err)
						return
					}
				}
			}()
		}
		group.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent cache misses deadlocked: a duplicate miss returned while holding the write lock")
	}
}

func worldWithLoader(t *testing.T, loader *asset.Loader) *core.World {
	t.Helper()
	world := core.NewWorld()
	if err := world.InsertResource(loader); err != nil {
		t.Fatal(err)
	}
	return world
}

func TestTextureProviderFollowsReplacedLoader(t *testing.T) {
	first, err := asset.NewLoader(fstest.MapFS{"a.png": {Data: testTexturePNG(t, 4)}}, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	world := worldWithLoader(t, first)
	provider := newTextureProvider(world)
	if _, err := provider.Texture("b.png"); err == nil {
		t.Fatal("b.png should not load before the swap")
	}
	second, err := asset.NewLoader(fstest.MapFS{"b.png": {Data: testTexturePNG(t, 4)}}, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := world.ReplaceResource(second); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Texture("b.png"); err != nil {
		t.Fatalf("after ReplaceResource the provider must use the new loader: %v", err)
	}
}
