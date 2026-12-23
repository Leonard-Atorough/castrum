package castrum

import (
	"errors"
	"testing"

	"github.com/Leonard-Atorough/castrum/animation"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
)

// WithResource must register a validated resource at construction, panic in
// New on an invalid one, and AddResource must reject invalid values without
// touching the world.
func TestWithResourceRegistersAndValidates(t *testing.T) {
	sets, err := animation.NewSets(map[string]animation.Set{
		"hero": {Name: "hero", States: map[string]animation.State{
			"idle": {Name: "idle", Loop: animation.Loop, Tracks: []animation.Track{
				{Name: "body", Source: "atlas.json", Frames: []string{"a"}, FPS: 10},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	g := New(WithResource(sets))
	got, ok := g.World().Resource[animation.Sets]()
	if !ok || got.Names()[0] != "hero" {
		t.Fatalf("Resource[Sets] = %v, %v; want the registered hero set", got, ok)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("New(WithResource(invalid)) did not panic")
		}
	}()
	New(WithResource(animation.Sets{})) // zero Sets fails Validate
}

func TestAddResourceValidates(t *testing.T) {
	g := New()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("InsertResource of an invalid resource should panic")
			}
		}()
		g.InsertResource(animation.Sets{})
	}()
	if g.World().HasResource[animation.Sets]() {
		t.Fatal("invalid AddResource registered a resource")
	}
}

func TestGameAssetResourcesAreProtected(t *testing.T) {
	game := New()
	loader := core.Must(game.World().Resource[*asset.Loader]())
	codecs := core.Must(game.World().Resource[*asset.Codecs]())
	replacement, err := asset.NewLoader(nil, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		replace func() error
	}{
		{"world loader", func() error { return game.World().ReplaceResource(replacement) }},
		{"game loader", func() error { return game.ReplaceResource(replacement) }},
		{"world codecs", func() error { return game.World().ReplaceResource(asset.NewCodecs()) }},
		{"game codecs", func() error { return game.ReplaceResource(asset.NewCodecs()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.replace(); !errors.Is(err, core.ErrResourceProtected) {
				t.Fatalf("replace = %v, want ErrResourceProtected", err)
			}
			if got := core.Must(game.World().Resource[*asset.Loader]()); got != loader {
				t.Fatal("loader changed after rejected replacement")
			}
			if got := core.Must(game.World().Resource[*asset.Codecs]()); got != codecs {
				t.Fatal("codecs changed after rejected replacement")
			}
		})
	}
}

func TestGameRejectsAssetResourceOverrides(t *testing.T) {
	loader, err := asset.NewLoader(nil, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		opt  option
	}{
		{"loader", WithResourceOverride(loader)},
		{"codecs", WithResourceOverride(asset.NewCodecs())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				err, ok := recover().(error)
				if !ok || !errors.Is(err, core.ErrResourceProtected) {
					t.Fatalf("New panic = %v, want ErrResourceProtected", err)
				}
			}()
			New(tc.opt)
		})
	}
}
