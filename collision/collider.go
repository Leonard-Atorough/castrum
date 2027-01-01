package collision

import (
	"math"

	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// ShapeKind identifies a collider's geometric shape.
type ShapeKind uint8

const (
	// ShapeInvalid represents an unset shape.
	ShapeInvalid ShapeKind = iota
	// ShapeRectangle represents a rectangle.
	ShapeRectangle
	// ShapeCircle represents a circle.
	ShapeCircle
)

type shape struct {
	kind        ShapeKind
	center      geom.Vector2
	radius      float64
	halfExtents geom.Vector2
}

// Collider defines an entity's collision shape and interaction
// filter. An entity must also have a [core.WorldTransform] to participate in
// detection. Adding a [core.Transform] normally supplies one. Each fixed
// tick, the collision system records detected overlaps in [Contacts].
//
// Use world transforms without scale, reflection, or shear for reliable
// collision geometry. A circle's radius is not scaled by its transform.
//
// The zero value has no shape and is not valid for spawning. Use
// [NewRectangleCollider] or [NewCircleCollider], then configure its
// filter and activation as needed. [Collider.Shape] reports the
// geometry kind, and [Collider.SetRectangle] or [Collider.SetCircle]
// replaces it.
type Collider struct {
	shape shape
	// Offset shifts the shape from the entity's local origin, for
	// hitboxes that are not centered on it.
	//
	// For example, place a foot collider below a sprite or a sword
	// collider in front of its owner.
	Offset geom.Vector2
	// Layers is the bitmask of layers this collider belongs to:
	// bit i is layer i. A collider may occupy any combination of the
	// 32 layers. The zero value belongs to no layer, so it collides
	// with nothing.
	//
	// The constructors place it on layer 0, and [Layers] builds the
	// bitmask from layer numbers.
	Layers uint32
	// Mask is the bitmask of layers this collider interacts with:
	// bit i is layer i. The zero value is an empty mask, which
	// collides with nothing.
	//
	// The constructors open it to every layer, and [Mask] builds the
	// bitmask from layer numbers.
	Mask uint32
	// Trigger marks contacts involving this collider as triggers.
	Trigger bool
	// Active controls whether the collider participates in detection.
	Active bool
}

// TrackChanges opts Collider into ECS change detection.
func (c Collider) TrackChanges() {}

// Shape reports the collider's shape kind. The zero-value collider reports
// [ShapeInvalid].
func (c Collider) Shape() ShapeKind {
	return c.shape.kind
}

// Validate returns an error if the shape is unsupported or has invalid
// geometry, or if the offset is non-finite. It rejects rather than normalizes
// invalid geometry. Any layer and mask bitmasks are valid, including zero.
func (c Collider) Validate() error {
	if err := validateShape(c.shape); err != nil {
		return err
	}
	if !geom.IsFinite(c.Offset.X) || !geom.IsFinite(c.Offset.Y) {
		return errs.Newf("collision", "Collider.Validate", "collider offset must be finite")
	}
	return nil
}

// SetRectangle replaces the collider's shape with a local-space rectangle.
// On error, the collider is unchanged. When the collider is stored in a
// world, write it back with the entity's Update or SetComponent API so ECS
// change detection observes the update.
func (c *Collider) SetRectangle(rect geom.Rect) error {
	if c == nil {
		return errs.Newf("collision", "Collider.SetRectangle", "cannot set shape on a nil Collider")
	}
	next := rectangleShape(rect)
	if err := validateShape(next); err != nil {
		return err
	}
	c.shape = next
	return nil
}

// SetCircle replaces the collider's shape with a local-space circle.
// On error, the collider is unchanged. When the collider is stored in a
// world, write it back with the entity's Update or SetComponent API so ECS
// change detection observes the update.
func (c *Collider) SetCircle(circle geom.Circle) error {
	if c == nil {
		return errs.Newf("collision", "Collider.SetCircle", "cannot set shape on a nil Collider")
	}
	next := circleShape(circle)
	if err := validateShape(next); err != nil {
		return err
	}
	c.shape = next
	return nil
}

// NewRectangleCollider creates an active rectangle collider on layer 0
// that listens to every layer. The rectangle is specified in local space.
func NewRectangleCollider(rect geom.Rect) (Collider, error) {
	return newCollider(rectangleShape(rect))
}

// NewCircleCollider creates an active circle collider on layer 0 that
// listens to every layer. The center is specified in local space.
func NewCircleCollider(circle geom.Circle) (Collider, error) {
	return newCollider(circleShape(circle))
}

// newCollider returns an active collider on layer 0 that listens to every
// layer. It validates shape before returning; invalid shapes produce an
// error. Set the fields to customize its filter, offset, trigger behavior,
// or activation. [Layers] and [Mask] convert layer indexes to bitmasks.
func newCollider(shape shape) (Collider, error) {
	collider := Collider{
		shape:  shape,
		Layers: 1,
		Mask:   math.MaxUint32,
		Active: true,
	}
	if err := collider.Validate(); err != nil {
		return Collider{}, err
	}
	return collider, nil
}

func validateShape(shape shape) error {
	switch shape.kind {
	case ShapeRectangle:
		if !geom.IsFinite(shape.center.X) || !geom.IsFinite(shape.center.Y) {
			return errs.Newf("collision", "validateShape", "rectangle center must be finite")
		}
		if shape.halfExtents.X <= 0 || shape.halfExtents.Y <= 0 {
			return errs.Newf("collision", "validateShape", "invalid rectangle")
		}
		if !geom.IsFinite(shape.halfExtents.X) || !geom.IsFinite(shape.halfExtents.Y) {
			return errs.Newf("collision", "validateShape", "rectangle halfExtents must be finite")
		}
	case ShapeCircle:
		if !geom.IsFinite(shape.center.X) || !geom.IsFinite(shape.center.Y) {
			return errs.Newf("collision", "validateShape", "circle center must be finite")
		}
		if shape.radius <= 0 {
			return errs.Newf("collision", "validateShape", "invalid circle")
		}
		if !geom.IsFinite(shape.radius) {
			return errs.Newf("collision", "validateShape", "circle radius must be finite")
		}
	default:
		return errs.Newf("collision", "validateShape", "unknown collider shape kind %d", shape.kind)
	}
	return nil
}

// CanCollideWith reports whether the layer/mask configuration allows
// the two colliders to interact: each must listen to at least one
// layer the other sits on. A one-sided mask does not collide.
func (c Collider) CanCollideWith(other Collider) bool {
	return c.Mask&other.Layers != 0 && other.Mask&c.Layers != 0
}

// Layers returns the bitmask for the given layer indexes for [Collider.Layers].
// For example, Layers(0, 2) includes layers 0 and 2. With no arguments it
// returns a zero bitmask, so the collider belongs to no layer.
//
// It returns an error for an index outside 0-31.
func Layers(layers ...int) (uint32, error) {
	return layersToMask("Layers", layers)
}

// Mask returns the bitmask for the given layer indexes for [Collider.Mask].
// For example, Mask(0) listens only to layer 0. With no arguments it returns
// a zero bitmask, so the collider listens to no layers.
//
// It returns an error for an index outside 0-31.
func Mask(layers ...int) (uint32, error) {
	return layersToMask("Mask", layers)
}

func layersToMask(name string, layers []int) (uint32, error) {
	var mask uint32
	for _, layer := range layers {
		if layer < 0 || layer > 31 {
			return 0, errs.Newf("collision", "layersToMask", "%s: layer %d is outside 0-31", name, layer)
		}
		mask |= 1 << layer
	}
	return mask, nil
}

func rectangleShape(rect geom.Rect) shape {
	return shape{
		kind:        ShapeRectangle,
		center:      rect.Center(),
		halfExtents: rect.Extents(),
	}
}

func circleShape(circle geom.Circle) shape {
	return shape{
		kind:   ShapeCircle,
		center: circle.Center,
		radius: circle.Radius,
	}
}
