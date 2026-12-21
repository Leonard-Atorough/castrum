package core

import (
	"math"

	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

const worldTransformShearTolerance = 1e-12

// WorldTransform maps points from entity-local space to world space. The
// engine initializes it when a [Transform] is added and updates it with
// [UpdateGlobalTransformSystem].
type WorldTransform geom.Transformation2D

// TrackChanges marks WorldTransform for component change tracking.
func (w WorldTransform) TrackChanges() {}

// Validate reports an error if w is non-finite, singular, or contains shear
// beyond the relative tolerance used for floating-point rounding.
func (w WorldTransform) Validate() error {
	m := geom.Transformation2D(w)
	if !m.A.IsFinite() || !m.B.IsFinite() || !m.T.IsFinite() {
		return errs.Newf("core", "WorldTransform.Validate", "WorldTransform must be finite and non-singular")
	}
	a, b := m.A.Normalize(), m.B.Normalize()
	if a == (geom.Vector2{}) || b == (geom.Vector2{}) || a.Cross(b) == 0 {
		return errs.Newf("core", "WorldTransform.Validate", "WorldTransform must be finite and non-singular")
	}
	if math.Abs(a.Dot(b)) > worldTransformShearTolerance {
		return errs.Newf("core", "WorldTransform.Validate", "WorldTransform must not contain shear")
	}
	return nil
}

// Concat returns the composition that applies w first, then other.
func (w WorldTransform) Concat(other WorldTransform) WorldTransform {
	return WorldTransform(geom.Transformation2D(w).Concat(geom.Transformation2D(other)))
}

// MapPoint applies w to p and returns the point in world space.
func (w WorldTransform) MapPoint(p geom.Vector2) geom.Vector2 {
	return geom.Transformation2D(w).MapPoint(p)
}

// Transform stores an entity's local position, rotation, scale, and offset in
// 2D space.
//
// When [World.NewEntity] or [Entity.AddComponent] adds a [Transform], the
// world also adds missing [WorldTransform] and [PrevTransform] components.
type Transform struct {
	// Position is the entity's local position in 2D space.
	Position geom.Vector2 `json:"position"`
	// Rotation is the entity's rotation in radians.
	Rotation float64 `json:"rotation"`
	// Scale is the entity's 2D scale. A zero component is treated as 1.
	Scale geom.Vector2 `json:"scale"`
	// Offset shifts the local origin before position, rotation, and scale are
	// applied.
	Offset geom.Vector2 `json:"offset"`
}

// TrackChanges marks Transform for component change tracking.
func (t Transform) TrackChanges() {}

// Matrix returns the affine transform described by t. Zero scale components
// are treated as 1, and Offset shifts the local origin.
func (t Transform) Matrix() geom.Transformation2D {
	scale := normalized(t.Scale)
	m := geom.NewTransformation2D(t.Position, t.Rotation, scale)
	if t.Offset != (geom.Vector2{}) {
		m = geom.Identity().Translate(t.Offset).Concat(m)

	}
	return m
}

func (t Transform) localSnapshot() PrevTransform {
	return PrevTransform{Position: t.Position, Rotation: t.Rotation, Scale: normalized(t.Scale)}
}

// PrevTransform stores an entity's world transform at the start of a fixed
// tick. Renderers interpolate between it and [WorldTransform] to smooth motion
// between ticks.
//
// Rotation is interpolated as a numeric value, not along the shortest arc.
//
// The capture system updates this component; game code should treat it as
// read-only. An entity without a [PrevTransform] is not rendered.
type PrevTransform struct {
	// Position is the snapshot position.
	Position geom.Vector2
	// Rotation is the snapshot rotation in radians.
	Rotation float64
	// Scale is the snapshot scale, with zero components normalized to 1.
	Scale geom.Vector2
}

// Transform returns p as a local [Transform] with zero Offset.
func (p PrevTransform) Transform() Transform {
	return Transform{Position: p.Position, Rotation: p.Rotation, Scale: p.Scale}
}

const (
	// PrevTransformSystemName is the name under which castrum.New registers
	// [UpdatePrevTransformSystem] in Tick.Prepare.
	PrevTransformSystemName = "engine.prev-transform"
	// GlobalTransformSystemName is the name under which castrum.New registers
	// [UpdateGlobalTransformSystem] in Tick.Resolve.
	GlobalTransformSystemName = "engine.global-transform"
)

// UpdatePrevTransformSystem returns a system that copies each entity's current
// [WorldTransform] into its [PrevTransform], when both components are present.
//
// Run it at the start of a fixed tick, before systems that change transforms,
// so the snapshot represents the tick's starting state. castrum.New registers
// it in Tick.Prepare under [PrevTransformSystemName].
func UpdatePrevTransformSystem() SystemFunc {
	var update *Query2[Transform, PrevTransform]
	return func(ctx *Context) error {
		if update == nil {
			update = NewQuery2[Transform, PrevTransform](ctx.World)
		}

		for _, row := range update.Execute() {
			*row.B = row.A.localSnapshot()
		}
		return nil
	}
}

// UpdateGlobalTransformSystem returns a system that synchronizes each
// [WorldTransform] from its entity's [Transform.Matrix]. It checks every
// matching entity and updates only matrices that differ, so direct row writes
// to Transform are picked up without calling MarkChanged.
//
// castrum.New registers it in Tick.Resolve under [GlobalTransformSystemName],
// after collision and camera-follow systems.
func UpdateGlobalTransformSystem() SystemFunc {
	var update *Query2[WorldTransform, Transform]
	return func(ctx *Context) error {
		if update == nil {
			update = NewQuery2[WorldTransform, Transform](ctx.World)
		}

		for _, row := range update.Execute() {
			next := WorldTransform(row.B.Matrix())
			if next != *row.A {
				*row.A = next
				row.MarkChanged()
			}
		}
		return nil
	}
}

// InterpolateTransform returns the pose lerped from prev to curr by alpha.
// Position and scale lerp linearly; rotation interpolates as a numeric value,
// not along the shortest arc. alpha is not clamped.
func InterpolateTransform(prev, curr Transform, alpha float64) Transform {
	return Transform{
		Position: prev.Position.Lerp(curr.Position, alpha),
		Rotation: prev.Rotation + (curr.Rotation-prev.Rotation)*alpha,
		Scale:    prev.Scale.Lerp(curr.Scale, alpha),
	}
}

func normalized(v geom.Vector2) geom.Vector2 {
	if v.X == 0 {
		v.X = 1
	}
	if v.Y == 0 {
		v.Y = 1
	}
	return v
}
