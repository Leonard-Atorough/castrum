package visual

import (
	"image/color"

	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// Style controls the appearance, visibility, and draw order of sprites, text,
// primitives, and animations. Its zero value is visible on layer 0, with
// default colors and no texture flips or shape outlines.
type Style struct {
	// Outline strokes a rectangle or ellipse instead of filling it. It requires
	// a positive StrokeWidth. Lines are always stroked; textures and text
	// ignore Outline.
	Outline bool `json:"outline,omitempty"`
	// StrokeWidth is the width of primitive outlines and lines in world units.
	// It must be finite and non-negative, and positive when Outline is set.
	StrokeWidth float64 `json:"strokeWidth,omitempty"`
	// Color tints texture pixels or sets the text or primitive color. Its RGB
	// components are premultiplied by alpha. A nil value leaves textures
	// untinted, defaults text to white, and defaults primitives to black; an
	// RGBA with zero alpha is explicitly transparent.
	Color *color.RGBA `json:"color,omitempty"`
	// Layer orders visuals from back to front, from 0 through 31.
	Layer uint8 `json:"layer,omitempty"`
	// SortOrder orders visuals within a layer; higher values draw on top.
	// Equal values are ordered by interpolated world Y, with higher Y on top.
	SortOrder int8 `json:"sortOrder,omitempty"`
	// Hidden excludes the component from collection.
	Hidden bool `json:"hidden,omitempty"`
	// FlipH mirrors a sprite or animation texture horizontally around its
	// center. Text and primitives are not flipped.
	FlipH bool `json:"flipH,omitempty"`
	// FlipV mirrors a sprite or animation texture vertically around its center.
	// Text and primitives are not flipped.
	FlipV bool `json:"flipV,omitempty"`
	// Blend controls how the sprite is blended with the background.
	Blend Blend `json:"blend,omitempty"`
	// Filter controls the texture filtering mode.
	Filter Filter `json:"filter,omitempty"`
}

// Validate returns an error if Layer is outside 0 through 31, StrokeWidth is
// negative or non-finite, Outline is set without a positive StrokeWidth, or
// Blend or Filter is invalid.
func (st Style) Validate() error {
	if st.Layer > 31 {
		return errs.Newf("visual", "Style.Validate", "layer must be 0-31")
	}
	if !geom.IsFinite(st.StrokeWidth) {
		return errs.Newf("visual", "Style.Validate", "stroke width must be finite")
	}
	if st.Outline && st.StrokeWidth <= 0 {
		return errs.Newf("visual", "Style.Validate", "outline requires a positive stroke width")
	}
	if st.StrokeWidth < 0 {
		return errs.Newf("visual", "Style.Validate", "stroke width must not be negative")
	}
	if !st.Blend.IsValid() {
		return errs.Newf("visual", "Style.Validate", "invalid blend mode %v", st.Blend)
	}
	if !st.Filter.IsValid() {
		return errs.Newf("visual", "Style.Validate", "invalid filter mode %v", st.Filter)
	}
	return nil
}
