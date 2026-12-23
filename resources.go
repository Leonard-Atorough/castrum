package castrum

import (
	"github.com/Leonard-Atorough/castrum/core"
)

// WithResource registers value as a world resource when [New] builds the game.
// [New] panics under the same conditions as [core.World.InsertResource]; use
// [WithResourceOverride] to replace a registered resource. Resource options
// apply in order, after engine resources and before features.
func WithResource[T any](value T) option {
	return optionFunc(func(o *Options) {
		o.resources = append(o.resources, func(w *core.World) {
			w.InsertResource(value)
		})
	})
}

// WithResourceOverride replaces the resource or provider of type T when [New]
// builds the game. If [core.World.ReplaceResource] fails, [New] panics with
// its error.
func WithResourceOverride[T any](value T) option {
	return optionFunc(func(o *Options) {
		o.resources = append(o.resources, func(w *core.World) {
			if err := w.ReplaceResource(value); err != nil {
				panic(err)
			}
		})
	})
}

// WithResourceProvider registers ctor to build the world resource of type T when
// [New] builds the game. The constructor runs on first access and may read
// other resources from the world. [New] panics if T is already registered;
// use [WithResourceOverride] to replace it. See [core.World.Provide].
func WithResourceProvider[T any](ctor func(*core.World) (T, error)) option {
	return optionFunc(func(o *Options) {
		o.resources = append(o.resources, func(w *core.World) {
			w.Provide(ctor)
		})
	})
}

// InsertResource sets value as a world resource on an existing game. It panics
// under the same conditions as [core.World.InsertResource]. Use
// [Game.ReplaceResource] to replace a resource.
func (g *Game) InsertResource[T any](value T) {
	g.world.InsertResource(value)
}

// ReplaceResource replaces the resource of type T on an existing game. It
// returns any error from [core.World.ReplaceResource].
func (g *Game) ReplaceResource[T any](value T) error {
	return g.world.ReplaceResource(value)
}
