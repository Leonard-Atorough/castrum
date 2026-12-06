package text

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

// Text draws one line of text centered on the entity's position, using the
// font named by Asset. The entity's transform scale applies to TextSize.
//
// The zero value is valid and draws nothing.
type Text struct {
	// Font is the ID of the font asset to render with.
	Font asset.ID `json:"asset,omitempty"`
	// Content is the single line to draw. Empty text draws nothing.
	Content string `json:"text,omitempty"`
	// Size is the font size in pixels before scaling.
	Size float64 `json:"textSize,omitempty"`
	// Style holds the visual style.
	Style sprite.Style `json:"style"`
	// TextLayout holds text layout style.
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
// empty Asset draws nothing; a set one requires a positive size and a
// single line.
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

type ComputedText struct {
	Lines  []TextLine
	Width  float64
	Height float64
}

type TextLine struct {
	Text   string
	Offset geom.Vector2
	Width  float64
}

// ComputeText computes layout for multiline text. It returns line offsets and overall size.
func ComputeText(font *asset.FontData, src Text) (ComputedText, error) {
	return ComputedText{}, nil
}

type TextLayout struct {
	Align Align `json:"align"`
	Wrap  Wrap  `json:"wrap"`
	// LineSpacing is extra space between lines.
	LineSpacing float64 `json:"lineSpacing,omitempty"`
	MaxWidth    float64 `json:"maxWidth,omitempty"`
	AnchorX     AnchorX `json:"anchorX,omitempty"`
	AnchorY     AnchorY `json:"anchorY,omitempty"`
}

func (ts TextLayout) Validate() error {
	if ts.LineSpacing < 0 || ts.LineSpacing > MaxLineSpacing {
		return fmt.Errorf("invalid line spacing")
	}
	if ts.Wrap == WrapWord && ts.MaxWidth <= 0 {
		return fmt.Errorf("max width required for word wrap")
	}
	if ts.MaxWidth > MaxLineWidth {
		return fmt.Errorf("max width too large")
	}
	return nil
}

type Align uint8

const (
	AlignCenter Align = iota
	AlignLeft
	AlignRight
)

func (a Align) String() string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignLeft:
		return "left"
	case AlignRight:
		return "right"
	}
	return ""
}

type Wrap uint8

const (
	WrapNone Wrap = iota
	WrapWord
)

func (w Wrap) String() string {
	switch w {
	case WrapNone:
		return "none"
	case WrapWord:
		return "word"
	}
	return ""
}

func (w Wrap) MarshalJSON() ([]byte, error) {
	return json.Marshal(w.String())
}

func (w Wrap) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "none":
		w = WrapNone
	case "word":
		w = WrapWord
	}
	return nil
}

type AnchorX uint8

const (
	AnchorXCenter AnchorX = iota
	AnchorXLeft
	AnchorXRight
)

func (ax AnchorX) String() string {
	switch ax {
	case AnchorXCenter:
		return "center"
	case AnchorXLeft:
		return "left"
	case AnchorXRight:
		return "right"
	}
	return ""
}

func (ax AnchorX) MarshalJSON() ([]byte, error) {
	return json.Marshal(ax.String())
}

func (ax *AnchorX) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "center":
		*ax = AnchorXCenter
	case "left":
		*ax = AnchorXLeft
	case "right":
		*ax = AnchorXRight
	}
	return nil
}

type AnchorY uint8

const (
	AnchorYCenter AnchorY = iota
	AnchorYTop
	AnchorYBottom
)

func (ay AnchorY) String() string {
	switch ay {
	case AnchorYCenter:
		return "center"
	case AnchorYTop:
		return "top"
	case AnchorYBottom:
		return "bottom"
	}
	return ""
}

func (ay AnchorY) MarshalJSON() ([]byte, error) {
	return json.Marshal(ay.String())
}

func (ay *AnchorY) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "center":
		*ay = AnchorYCenter
	case "top":
		*ay = AnchorYTop
	case "bottom":
		*ay = AnchorYBottom
	}
	return nil
}

const (
	MaxLineWidth   = 1000
	MaxLineSpacing = 100
)
