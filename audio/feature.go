package audio

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum/core"
)

// Feature installs the game's mixer, listener, backend, and audio systems.
// Castrum installs it by default.
type Feature struct{}

// Register installs audio resources and frame systems.
func (Feature) Register(r *core.Registrar) error {
	if err := r.InsertResource(NewMixer()); err != nil {
		return fmt.Errorf("audio: insert mixer: %w", err)
	}
	if err := r.InsertResource(&Listener{}); err != nil {
		return fmt.Errorf("audio: insert listener: %w", err)
	}
	backend := &Backend{}
	if err := r.InsertResource(backend); err != nil {
		return fmt.Errorf("audio: insert backend: %w", err)
	}
	reconciler := NewAudioSystem(nil)
	attached := false
	if err := r.AddSystemFirst(core.PhaseFrame, "engine.audio-prepare", func(*core.Context) error {
		if controller := backend.Controller(); !attached && controller != nil {
			reconciler = NewAudioSystem(controller)
			attached = true
		}
		return nil
	}); err != nil {
		return fmt.Errorf("audio: register prepare system: %w", err)
	}
	if err := r.AddSystemLast(core.PhaseFrame, SystemName, func(ctx *core.Context) error {
		return reconciler(ctx)
	}); err != nil {
		return fmt.Errorf("audio: register reconciliation system: %w", err)
	}
	return nil
}
