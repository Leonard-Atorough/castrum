package castrum_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/scene"
)

type gameResource struct {
	name string
}

type gameFeature struct {
	name string
}

func (f gameFeature) Register(r *core.Registrar) error {
	return r.InsertResource(&gameResource{name: f.name})
}

func TestNewWithFeatures(t *testing.T) {
	config := castrum.DefaultConfig()
	config.Title = "feature game"
	config.FixedTPS = 30
	g := castrum.NewWithFeatures(config, scene.Feature{}, gameFeature{name: "ready"})
	if g.Options().Title != config.Title || g.Options().FixedTPS != config.FixedTPS {
		t.Fatal("game did not use the supplied configuration")
	}

	director := g.World().MustResource[*scene.Director]()
	entered := ""
	root := scene.Of(func(string) scene.Node { return scene.Node{Key: "root"} })
	id, err := director.Load(root, "", scene.WithHooks(scene.Hooks{
		Enter: func(ctx *core.Context, _ *scene.Handle) error {
			resource, err := ctx.World.Resource[*gameResource]()
			if err != nil {
				return err
			}
			entered = resource.name
			return nil
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Startup(); err != nil {
		t.Fatal(err)
	}
	if !director.Live(id) || entered != "ready" {
		t.Fatalf("scene live = %t, resource = %q", director.Live(id), entered)
	}

	other := castrum.NewWithFeatures(config, scene.Feature{}, gameFeature{name: "other"})
	if director == other.World().MustResource[*scene.Director]() {
		t.Fatal("games share a scene director")
	}
}

func TestNewWithFeaturesRejectsInvalidConstruction(t *testing.T) {
	for _, tt := range []struct {
		name     string
		config   castrum.Config
		features []core.Feature
		want     string
	}{
		{"zero config", castrum.Config{}, nil, "FixedTPS"},
		{"nil feature", castrum.DefaultConfig(), []core.Feature{nil}, "feature must not be nil"},
		{"duplicate scene", castrum.DefaultConfig(), []core.Feature{scene.Feature{}, scene.Feature{}}, "already registered"},
		{"default audio", castrum.DefaultConfig(), []core.Feature{audio.Feature{}}, "already registered"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if got == nil || !strings.Contains(fmt.Sprint(got), tt.want) {
					t.Fatalf("panic = %v, want %q", got, tt.want)
				}
			}()
			castrum.NewWithFeatures(tt.config, tt.features...)
		})
	}
}

func ExampleNewWithFeatures() {
	config := castrum.DefaultConfig()
	config.Title = "My game"
	game := castrum.NewWithFeatures(config, scene.Feature{}, gameFeature{name: "ready"})

	fmt.Println(game.World().MustResource[*gameResource]().name)
	// Output: ready
}
