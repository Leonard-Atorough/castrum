package primitive

import (
	"fmt"
	"math"

	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

// Rectangle draws a filled or outlined rectangle centered on the entity's local origin.
type Rectangle struct {
	// Size is the positive finite width and height in entity-local units.
	Size geom.Vector2 `json:"size"`
	// Style controls color, visibility, outlines, and draw ordering.
	Style sprite.Style `json:"style"`
}

// Validate returns an error if Size is not positive and finite or Style is invalid.
func (r Rectangle) Validate() error {
	if err := r.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if !isFiniteVector(r.Size) || r.Size.X <= 0 || r.Size.Y <= 0 {
		return fmt.Errorf("rectangle size must be positive and finite")
	}
	return nil
}

// Ellipse draws a filled or outlined ellipse centered on the entity's local origin.
type Ellipse struct {
	// Radii are the positive finite horizontal and vertical radii in entity-local units.
	Radii geom.Vector2 `json:"radii"`
	// Style controls color, visibility, outlines, and draw ordering.
	Style sprite.Style `json:"style"`
}

// Validate returns an error if either radius is not positive and finite or Style is invalid.
func (e Ellipse) Validate() error {
	if err := e.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if !isFiniteVector(e.Radii) || e.Radii.X <= 0 || e.Radii.Y <= 0 {
		return fmt.Errorf("ellipse radii must be positive and finite")
	}
	return nil
}

// Line draws a segment with endpoints relative to the entity's local origin.
type Line struct {
	// From is the finite local-space start point. The zero vector is valid.
	From geom.Vector2 `json:"from"`
	// To is the finite local-space end point and must differ from From.
	To geom.Vector2 `json:"to"`
	// Style controls color, visibility, outlines, and draw ordering.
	Style sprite.Style `json:"style"`
}

// Validate returns an error if either endpoint is non-finite, the endpoints
// are equal, or Style is invalid.
func (l Line) Validate() error {
	if err := l.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if !isFiniteVector(l.From) || !isFiniteVector(l.To) {
		return fmt.Errorf("line endpoints must be finite")
	}
	if l.From == l.To {
		return fmt.Errorf("line endpoints must be distinct")
	}
	return nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func isFiniteVector(v geom.Vector2) bool {
	return isFinite(v.X) && isFinite(v.Y)
}
