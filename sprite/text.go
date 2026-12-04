package sprite

import (
	"fmt"
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
)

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
	Style Style `json:"style"`
	// TextStyle holds text layout style.
	TextStyle TextStyle `json:"textStyle"`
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

type ComputedText struct {
	Lines  []DynamicLine `json:"lines,omitempty"`
	Width  float64       `json:"width,omitempty"`
	Height float64       `json:"height,omitempty"`
}

type DynamicLine struct {
	Text   string       `json:"text,omitempty"`
	Offset geom.Vector2 `json:"offset"`
	Width  float64      `json:"width,omitempty"`
}

func ComputeText(font *asset.FontData, src Text) (ComputedText, error)

// Missing Style properties for the text. Either one TextStyle struct or several structs. undecided.

type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

type Wrap uint8

const (
	WrapNone Wrap = iota
	WrapWord
)

const (
	MaxLineWidth   = 1000
	MaxLineSpacing = 100
)

type TextStyle struct {
	Align       Align   `json:"align"`
	Wrap        Wrap    `json:"wrap"`
	LineSpacing float64 `json:"lineSpacing,omitempty"`
	MaxWidth    float64 `json:"maxWidth,omitempty"`
}
