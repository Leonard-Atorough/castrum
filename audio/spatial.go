package audio

import (
	"fmt"
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/render"
)

// ListenerMode selects how a listener is positioned.
type ListenerMode int

const (
	// FollowCamera uses the primary camera entity's transform position and rotation.
	FollowCamera ListenerMode = iota
	// FixedPosition uses the listener's position and world axes.
	FixedPosition
)

// Listener controls spatial playback for sources in the world.
// The zero value disables spatialization.
type Listener struct {
	// Enabled enables spatialization for sources that opt in.
	Enabled bool
	// Mode selects camera-following or a fixed position.
	Mode ListenerMode
	// Position is the world-space listener position in [FixedPosition] mode.
	Position geom.Vector2
	// Range is the positive finite distance in world units at which sound is
	// silent. Lateral displacement is divided by Range before it offsets
	// Balance.
	Range float64
}

type spatialPass struct {
	ctx      *core.Context
	resolved bool
	listener *Listener
	position geom.Vector2
	rotation float64
}

func (p *spatialPass) resolve() error {
	listener, err := p.ctx.World.Resource[*Listener]()
	if err != nil {
		return fmt.Errorf("castrum: audio: spatialPass.resolve: resolve listener: %w; provide *audio.Listener or construct the game with castrum.New", err)
	}
	if listener == nil {
		return fmt.Errorf("castrum: audio: spatialPass.resolve: listener must not be nil")
	}
	p.listener = listener
	if !listener.Enabled {
		p.resolved = true
		return nil
	}
	if !finite(listener.Range) || listener.Range <= 0 {
		return fmt.Errorf("castrum: audio: spatialPass.resolve: listener range must be positive and finite, got %v", listener.Range)
	}
	switch listener.Mode {
	case FixedPosition:
		p.position = listener.Position
	case FollowCamera:
		entity, ok := render.PrimaryCamera(p.ctx.World)
		if !ok {
			return fmt.Errorf("castrum: audio: spatialPass.resolve: camera listener requires a primary camera")
		}
		transform, ok := entity.Component[core.WorldTransform](p.ctx.World)
		if !ok {
			return fmt.Errorf("castrum: audio: spatialPass.resolve: camera listener requires a camera WorldTransform")
		}
		p.position, p.rotation, _ = geom.Transformation2D(transform).FromMatrix()
	default:
		return fmt.Errorf("castrum: audio: spatialPass.resolve: invalid listener mode %d", listener.Mode)
	}
	if !finite(p.position.X) || !finite(p.position.Y) || !finite(p.rotation) {
		return fmt.Errorf("castrum: audio: spatialPass.resolve: listener position and rotation must be finite")
	}
	p.resolved = true
	return nil
}

func (p *spatialPass) apply(entity core.Entity, s Settings, want *Playback) error {
	if !s.Spatial {
		return nil
	}
	if !p.resolved {
		if err := p.resolve(); err != nil {
			return err
		}
	}
	if !p.listener.Enabled {
		return nil
	}
	transform, ok := entity.Component[core.WorldTransform](p.ctx.World)
	if !ok {
		return fmt.Errorf("castrum: audio: spatialPass.apply: entity %d: spatial source requires a WorldTransform", entity.ID())
	}
	position := geom.Transformation2D(transform).T
	if !finite(position.X) || !finite(position.Y) {
		return fmt.Errorf("castrum: audio: spatialPass.apply: entity %d: spatial source position must be finite", entity.ID())
	}
	delta := position.Sub(p.position)
	local := delta.Rotate(-p.rotation)
	if !finite(delta.X) || !finite(delta.Y) || !finite(local.X) || !finite(local.Y) {
		return fmt.Errorf("castrum: audio: spatialPass.apply: entity %d: spatial displacement must be finite", entity.ID())
	}
	t := math.Min(math.Hypot(delta.X, delta.Y)/p.listener.Range, 1)
	curve := geom.EaseLinear
	if s.Attenuation != "" {
		named, ok := geom.EaseByName(s.Attenuation)
		if !ok {
			return fmt.Errorf("castrum: audio: spatialPass.apply: entity %d: attenuation ease %q is not registered in geom", entity.ID(), s.Attenuation)
		}
		curve = named
	}
	attenuation := curve(t)
	want.Volume *= 1 - attenuation
	want.Balance = math.Max(-1, math.Min(1, s.Balance+local.X/p.listener.Range))
	return nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
