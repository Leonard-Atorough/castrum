// Package sprite provides components for drawing textures, sheet regions,
// and single-line text.
//
// Attach a [Sprite] or [Text] and a core.Transform to an entity to draw it
// at the entity's position. The render collector also requires the transform's
// core.PrevTransform, normally added by the entity API.[Style]
// controls the appearance and ordering of primitive and animated visuals.
//
// Components store asset IDs rather than loaded assets. The render collector
// resolves those IDs when needed; validation does not load assets or check
// that they exist. Runtime zero values are valid and draw nothing, while
// authored file content must name an asset.
package sprite

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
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
}

// Validate returns an error if Layer is outside 0 through 31, StrokeWidth is
// negative or non-finite, or Outline is set without a positive StrokeWidth.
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

// Sprite draws an image centered on the entity's position. Asset names a
// texture when Region is empty, or a sheet document when Region is set.
// The entity's transform applies to the image.
//
// The zero value is valid and draws nothing. Authored file content requires
// an asset; see [Sprite.Authored].
type Sprite struct {
	// Asset is the texture ID, or the sheet document ID when Region is set.
	Asset asset.ID `json:"asset,omitempty"`
	// Region is the sheet region to draw. An empty value selects the whole
	// texture named by Asset.
	Region string `json:"region,omitempty"`
	// Style controls appearance, visibility, and draw order.
	Style Style `json:"style"`
}

// Authored returns an error if Asset is empty. File loading applies this
// requirement in addition to validation; runtime components may omit Asset.
func (s Sprite) Authored() error {
	if s.Asset == "" {
		return fmt.Errorf("authored sprite requires an asset")
	}
	return nil
}

// Validate returns an error if Style is invalid, Region is set without Asset,
// or a sheet Asset is not a valid file reference. It does not check whether
// the asset or region exists. An empty Asset and Region are valid and draw
// nothing.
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

// Text draws one line centered on the entity's position using the font named
// by Asset. The entity's transform applies to the text, including its size.
//
// The zero value is valid and draws nothing.
type Text struct {
	// Asset is the font asset ID. An empty value draws nothing.
	Asset asset.ID `json:"asset,omitempty"`
	// Text is the single line to draw. Empty text draws nothing.
	Text string `json:"text,omitempty"`
	// TextSize is the font size in pixels before scaling. It must be positive
	// and finite when Asset is set.
	TextSize float64 `json:"textSize,omitempty"`
	// Style controls color, visibility, and draw order.
	Style Style `json:"style"`
}

// Authored returns an error if Asset is empty. File loading applies this
// requirement in addition to validation; runtime components may omit Asset.
func (t Text) Authored() error {
	if t.Asset == "" {
		return fmt.Errorf("authored text requires a font")
	}
	return nil
}

// Validate returns an error if Style is invalid. When Asset is set, TextSize
// must be positive and finite and Text must not contain carriage returns or
// newlines. Without an Asset, Text and TextSize are not checked and nothing
// is drawn. Validate does not check whether the font exists.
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

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
