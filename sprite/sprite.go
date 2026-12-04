// Package sprite defines the visual components: one component per visual
// concept - [Sprite] for textures and sheet regions, [Text] for text, and
// [Rectangle], [Ellipse], and [Line] for geometry.
//
// Each component is plain data with JSON tags and holds asset IDs, never
// runtime pointers; asset resolution happens in the render collector. An
// entity may carry components from more than one kind - a Sprite and a Text,
// say - and each contributes its own draw item. Each kind permits at most
// one component per entity, per the world's one-value-per-type rule.
package sprite

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
)

// Style controls sprite ordering, color, outline, flips, and visibility.
// The zero value is a visible, plain sprite on layer 0.
type Style struct {
	// Outline strokes a primitive's border instead of filling it. It requires a
	// positive StrokeWidth and has no effect on non-primitive components.
	Outline bool `json:"outline,omitempty"`
	// StrokeWidth is the outline width in world units. It must not be
	// negative and must be positive when Outline is set.
	StrokeWidth float64 `json:"strokeWidth,omitempty"`
	// Color tints texture pixels or sets the text or primitive color. Its RGB
	// components are premultiplied by alpha. A nil value leaves textures
	// untinted, defaults text to white, and defaults primitives to black; an
	// RGBA with zero alpha is explicitly transparent.
	Color *color.RGBA `json:"color,omitempty"`
	// Layer orders sprites from back to front, from 0 through 31.
	Layer uint8 `json:"layer,omitempty"`
	// SortOrder orders visuals within a layer; higher values draw on top.
	// Equal values are ordered by world Y.
	SortOrder int8 `json:"sortOrder,omitempty"`
	// Hidden excludes the component from collection.
	Hidden bool `json:"hidden,omitempty"`
	// FlipH mirrors Sprite's texture or sheet region horizontally; text
	// and primitives are not flipped.
	FlipH bool `json:"flipH,omitempty"`
	// FlipV mirrors Sprite's texture or sheet region vertically.
	FlipV bool `json:"flipV,omitempty"`
}

// Validate reports an error if the layer or stroke width is invalid.
func (st Style) Validate() error {
	if st.Layer > 31 {
		return fmt.Errorf("layer must be 0-31")
	}
	if !isFinite(st.StrokeWidth) {
		return fmt.Errorf("stroke width must be finite")
	}
	if st.Outline && st.StrokeWidth <= 0 {
		return fmt.Errorf("outline requires a positive stroke width")
	}
	if st.StrokeWidth < 0 {
		return fmt.Errorf("stroke width must not be negative")
	}
	return nil
}

// Sprite draws an image: a whole texture named by Asset, or, when Region is
// set, the named Region of the sheet document named by Asset. Region
// presence selects the source: an empty Asset draws nothing.
//
// The zero value is valid and draws nothing. Authored file content may not
// omit the asset; see [Sprite.Authored].
type Sprite struct {
	// Asset is the texture ID, or the sheet document ID when Region is set.
	Asset asset.ID `json:"asset,omitempty"`
	// Region is the sheet region to draw. An empty value selects the whole
	// texture named by Asset.
	Region string `json:"region,omitempty"`
	// Style holds the visual style.
	Style Style `json:"style,omitempty"`
}

// Authored reports an error when the sprite has no asset. File content must
// name one; runtime zero values stay legal.
func (s Sprite) Authored() error {
	if s.Asset == "" {
		return fmt.Errorf("authored sprite requires an asset")
	}
	return nil
}

// Validate reports whether the sprite's source and style are valid. An empty
// Asset draws nothing; a set Region requires a sheet-valid Asset.
func (s Sprite) Validate() error {
	if err := s.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if s.Asset == "" {
		if s.Region != "" {
			// A region names something in a sheet; without an asset it is
			// configuration nonsense, not a drawable.
			return fmt.Errorf("region %q without an asset", s.Region)
		}
		// Style without a picture: legal, not drawn.
		return nil
	}
	if s.Region == "" {
		return nil
	}
	if err := asset.FileSheet(s.Asset).Validate(); err != nil {
		return fmt.Errorf("sheet source: %w", err)
	}
	return nil
}

// Text draws one line of text centered on the entity's position, using the
// font named by Asset. The entity's transform scale applies to TextSize.
//
// The zero value is valid and draws nothing.
type Text struct {
	// Asset is the ID of the font asset to render with.
	Asset asset.ID `json:"asset,omitempty"`
	// Text is the single line to draw. Empty text draws nothing.
	Text string `json:"text,omitempty"`
	// TextSize is the font size in pixels before scaling.
	TextSize float64 `json:"textSize,omitempty"`
	// Style holds the visual style.
	Style Style `json:"style,omitempty"`
}

// Authored reports whether the text is acceptable as authored file
// content: file text requires a font. Runtime zero values stay legal.
func (t Text) Authored() error {
	if t.Asset == "" {
		return fmt.Errorf("authored text requires a font")
	}
	return nil
}

// Validate reports whether the text component and its style are valid. An
// empty Asset draws nothing; a set one requires a positive size and a
// single line.
func (t Text) Validate() error {
	if err := t.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if t.Asset == "" {
		// No font: nothing to draw.
		return nil
	}
	if t.TextSize <= 0 || math.IsNaN(t.TextSize) || math.IsInf(t.TextSize, 0) {
		return fmt.Errorf("text size must be a positive number of pixels")
	}
	if strings.ContainsAny(t.Text, "\r\n") {
		return fmt.Errorf("text is single-line; use one Text component per line")
	}
	return nil
}

// Rectangle draws a filled or outlined rectangle centered on the entity's position.
type Rectangle struct {
	// Size is the width and height in world units; both must be positive and finite.
	Size geom.Vector2 `json:"size"`
	// Style holds the visual style.
	Style Style `json:"style,omitempty"`
}

// Validate reports whether the rectangle's size and style are valid.
func (r Rectangle) Validate() error {
	if err := r.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if !isFiniteVector(r.Size) || r.Size.X <= 0 || r.Size.Y <= 0 {
		return fmt.Errorf("rectangle size must be positive and finite")
	}
	return nil
}

// Ellipse draws a filled or outlined ellipse centered on the entity's position.
type Ellipse struct {
	// Radii are the horizontal and vertical radii; both must be positive and finite.
	Radii geom.Vector2 `json:"radii"`
	// Style holds the visual style.
	Style Style `json:"style,omitempty"`
}

// Validate reports whether the ellipse's radii and style are valid.
func (e Ellipse) Validate() error {
	if err := e.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if !isFiniteVector(e.Radii) || e.Radii.X <= 0 || e.Radii.Y <= 0 {
		return fmt.Errorf("ellipse radii must be positive and finite")
	}
	return nil
}

// Line draws a segment between two endpoints relative to the entity's position.
type Line struct {
	// From is the finite start point.
	From geom.Vector2 `json:"from,omitempty"`
	// To is the finite end point; it must differ from From.
	To geom.Vector2 `json:"to"`
	// Style holds the visual style.
	Style Style `json:"style,omitempty"`
}

// Validate reports whether the line's endpoints and style are valid.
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
