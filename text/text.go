package text

import (
	"fmt"
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/sprite"
)

// Text describes text to draw on an entity.
//
// The zero value is valid and draws nothing.
type Text struct {
	// Font is the ID of the font asset to render with.
	Font asset.ID `json:"asset,omitempty"`
	// Content is the text to draw. Empty text draws nothing.
	Content string `json:"text,omitempty"`
	// Size is the font size in pixels before scaling.
	Size float64 `json:"textSize,omitempty"`
	// Style holds the visual style.
	Style sprite.Style `json:"style"`
	// TextLayout holds paragraph layout options.
	TextLayout TextLayout `json:"textLayout"`
}

// Authored reports whether the text is acceptable as authored file
// content: file text requires a font. Runtime zero values stay legal.
func (t Text) Authored() error {
	if t.Font == "" {
		return fmt.Errorf("authored text requires a font")
	}
	return nil
}

// Validate reports whether the text component and its style are valid. An
// empty Font draws nothing.
func (t Text) Validate() error {
	if err := t.Style.Validate(); err != nil {
		return fmt.Errorf("style: %w", err)
	}
	if err := t.TextLayout.Validate(); err != nil {
		return fmt.Errorf("textLayout: %w", err)
	}
	if t.Font == "" {
		return nil
	}
	if t.Size <= 0 || math.IsNaN(t.Size) || math.IsInf(t.Size, 0) {
		return fmt.Errorf("text size must be a positive number of pixels")
	}
	if strings.Contains(t.Content, "\r") {
		return fmt.Errorf("text may not contain carriage returns; use \\n")
	}
	return nil
}

// TrackChanges opts text into change detection.
func (t Text) TrackChanges() {}
