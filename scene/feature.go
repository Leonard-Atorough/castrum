package scene

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum/core"
)

// Feature installs a scene director and its systems.
type Feature struct{}

// Register provides a director and registers its startup and pre-frame systems.
func (Feature) Register(r *core.Registrar) error {
	director := NewDirector()
	if err := r.InsertResource(director); err != nil {
		return fmt.Errorf("scene: provide director: %w", err)
	}
	if err := r.AddSystemFirst(core.PhaseStartup, StartupSystemName, director.System()); err != nil {
		return fmt.Errorf("scene: register startup system: %w", err)
	}
	if err := r.AddSystemFirst(core.PhasePreFrame, FrameSystemName, director.System()); err != nil {
		return fmt.Errorf("scene: register frame system: %w", err)
	}
	return nil
}
