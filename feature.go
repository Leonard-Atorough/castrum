package castrum

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/internal/runtime"
)

// WithFeature registers f during [New], after engine and option resources.
// Features run in option order; a nil feature or registration error makes
// [New] panic. Repeated features are registered separately.
func WithFeature(f core.Feature) option {
	return optionFunc(func(o *Options) {
		o.features = append(o.features, feature{
			name: fmt.Sprintf("%T", f),
			enable: func(g *Game, _ *Options) error {
				return g.registerFeature(f)
			},
		})
	})
}

func (g *Game) registerFeature(f core.Feature) error {
	if f == nil {
		return fmt.Errorf("feature must not be nil")
	}
	boundary := func(first bool) func(core.Phase, string, core.SystemFunc) error {
		return func(phase core.Phase, name string, system core.SystemFunc) error {
			if phase < core.PhasePreStartup || phase > core.PhasePostFixed {
				return fmt.Errorf("invalid phase %s", phase)
			}
			if system == nil {
				return fmt.Errorf("system %q must not be nil", name)
			}
			entry := runtime.Entry{Name: name, System: system}
			if first {
				return g.schedule(phase).AddFirst(entry)
			}
			return g.schedule(phase).SetClosing(entry)
		}
	}
	return f.Register(core.NewRegistrar(g.world, func(phase core.Phase, name string, system core.SystemFunc) error {
		if system == nil {
			return fmt.Errorf("system %q must not be nil", name)
		}
		return g.AddSystem(phase, name, system)
	}, boundary(true), boundary(false)))
}
