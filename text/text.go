package text

import (
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/visual"
)

// Text describes the content, font, layout, and drawing style of an entity's
// text. The zero value is an inactive component.
type Text struct {
	// Font identifies the font asset. An empty ID defaults to [builtin.Font].
	Font asset.ID `json:"font,omitempty"`
	// Content is the text content. It uses '\n' for line breaks.
	Content string `json:"content,omitempty"`
	// Size is the font size in pixels. It must be positive and finite when Font or Content is set.
	Size       float64      `json:"textSize,omitempty"`
	Style      visual.Style `json:"style"`
	TextLayout TextLayout   `json:"textLayout"`
}

// Authored reports whether text meets additional authored-file requirements.
// Text has no additional requirements beyond [Text.Validate].
func (t Text) Authored() error {
	return nil
}

// ResolvedFont returns Font, or [builtin.Font] when Font is empty.
func (t Text) ResolvedFont() asset.ID {
	if t.Font == "" {
		return builtin.Font
	}
	return t.Font
}

// Validate checks the style, layout, size, and text content.
func (t Text) Validate() error {
	if err := t.Style.Validate(); err != nil {
		return errs.Wrapf("text", "Text.Validate", err, "style")
	}
	if err := t.TextLayout.Validate(); err != nil {
		return errs.Wrapf("text", "Text.Validate", err, "textLayout")
	}
	if t.Font == "" && t.Content == "" {
		return nil
	}
	if t.Size <= 0 || math.IsNaN(t.Size) || math.IsInf(t.Size, 0) {
		return errs.Newf("text", "Text.Validate", "text size must be a positive number of pixels")
	}
	if strings.Contains(t.Content, "\r") {
		return errs.Newf("text", "Text.Validate", "text may not contain carriage returns; use \\\\n")
	}
	return nil
}

// TrackChanges marks Text for ECS change tracking.
func (t Text) TrackChanges() {}
