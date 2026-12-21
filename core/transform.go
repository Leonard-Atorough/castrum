package core

import (
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// WorldTransform maps points from entity-local space to world space, including
// ancestor transforms. When a [Transform] is added, a missing WorldTransform
// is initialized from its local matrix. [NewTransformPropagationSystem]
// updates it from the hierarchy. The affine matrix can represent shear.
type WorldTransform geom.Transformation2D

// TrackChanges marks WorldTransform for component change tracking.
func (w WorldTransform) TrackChanges() {}

// Validate reports an error if any matrix component is non-finite, or if the
// determinant is zero and either basis vector's squared length exceeds 1e-300.
// Zero and sufficiently small bases are accepted.
func (w WorldTransform) Validate() error {
	m := geom.Transformation2D(w)
	if !m.A.IsFinite() || !m.B.IsFinite() || !m.T.IsFinite() {
		return errs.Newf("core", "WorldTransform.Validate", "WorldTransform must be finite and non-singular")
	}
	if det := m.Determinant(); det == 0 &&
		(m.A.LengthSquared() > 1e-300 || m.B.LengthSquared() > 1e-300) {
		return errs.Newf("core", "WorldTransform.Validate", "WorldTransform must be finite and non-singular")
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
// When [World.NewEntity] or [Entity.AddComponent] adds a Transform, the world
// also adds missing [WorldTransform] and [PrevTransform] components. With a
// [Parent], the transform is relative to that parent.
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
	return PrevTransform(t.Matrix())
}

// PrevTransform stores an entity's local transform matrix at the start of a
// fixed tick. Rendering interpolates this matrix with the current
// [Transform.Matrix] and composes it with the interpolated parent transforms.
//
// The capture system updates this component; game code should treat it as
// read-only. An entity without a [PrevTransform] is not rendered.
type PrevTransform geom.Transformation2D

const (
	// PrevTransformSystemName is the name under which castrum.New registers
	// [UpdatePrevTransformSystem] in Tick.Prepare.
	PrevTransformSystemName = "engine.prev-transform"
)

// UpdatePrevTransformSystem returns a system that copies each entity's current
// local [Transform.Matrix] into its [PrevTransform], when both components are
// present. The system binds to the world of its first call.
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

func normalized(v geom.Vector2) geom.Vector2 {
	if v.X == 0 {
		v.X = 1
	}
	if v.Y == 0 {
		v.Y = 1
	}
	return v
}
