package text

import (
	"encoding/json"
	"fmt"
	"math"
)

// TextLayout controls line breaks and placement. The zero value centers each
// line in the block, centers the block on the origin, and wraps only at newlines.
type TextLayout struct {
	Align Align `json:"align"`
	Wrap  Wrap  `json:"wrap"`
	// LineSpacing adds space between adjacent lines, in pixels (0 to MaxLineSpacing).
	LineSpacing float64 `json:"lineSpacing,omitempty"`
	// MaxWidth is the word-wrap threshold in pixels, not a fixed block width.
	// For word wrapping it must be positive, finite, and at most MaxLineWidth.
	MaxWidth float64 `json:"maxWidth,omitempty"`
	AnchorX  AnchorX `json:"anchorX,omitempty"`
	AnchorY  AnchorY `json:"anchorY,omitempty"`
}

// Validate checks the alignment, wrapping, anchors, line spacing, and width.
func (ts TextLayout) Validate() error {
	if ts.Align.String() == "" {
		return fmt.Errorf("castrum: text: TextLayout.Validate: invalid alignment %d", ts.Align)
	}
	if ts.Wrap.String() == "" {
		return fmt.Errorf("castrum: text: TextLayout.Validate: invalid wrap mode %d", ts.Wrap)
	}
	if ts.AnchorX.String() == "" {
		return fmt.Errorf("castrum: text: TextLayout.Validate: invalid horizontal anchor %d", ts.AnchorX)
	}
	if ts.AnchorY.String() == "" {
		return fmt.Errorf("castrum: text: TextLayout.Validate: invalid vertical anchor %d", ts.AnchorY)
	}
	if math.IsNaN(ts.LineSpacing) || ts.LineSpacing < 0 || ts.LineSpacing > MaxLineSpacing {
		return fmt.Errorf("castrum: text: TextLayout.Validate: invalid line spacing")
	}
	if ts.Wrap == WrapWord && (ts.MaxWidth <= 0 || math.IsNaN(ts.MaxWidth) || math.IsInf(ts.MaxWidth, 0)) {
		return fmt.Errorf("castrum: text: TextLayout.Validate: word wrap requires a positive finite max width")
	}
	if ts.MaxWidth > MaxLineWidth {
		return fmt.Errorf("castrum: text: TextLayout.Validate: max width too large")
	}
	return nil
}

// Align positions each line horizontally within the width of the widest line.
type Align uint8

const (
	AlignCenter Align = iota // AlignCenter centers each line.
	AlignLeft                // AlignLeft aligns lines to the left.
	AlignRight               // AlignRight aligns lines to the right.
)

// String returns the alignment name, or an empty string for an unknown value.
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

func (a Align) MarshalJSON() ([]byte, error) {
	if a.String() == "" {
		return nil, fmt.Errorf("castrum: text: Align.MarshalJSON: invalid alignment %d", a)
	}
	return json.Marshal(a.String())
}

func (a *Align) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "center":
		*a = AlignCenter
	case "left":
		*a = AlignLeft
	case "right":
		*a = AlignRight
	default:
		return fmt.Errorf("castrum: text: Align.UnmarshalJSON: invalid alignment %q", s)
	}
	return nil
}

// Wrap selects how lines break in addition to explicit newlines.
type Wrap uint8

const (
	// WrapNone breaks lines only at explicit newlines.
	WrapNone Wrap = iota
	// WrapWord discards whitespace at automatic breaks and never splits a word,
	// even if it exceeds MaxWidth. Other whitespace is preserved.
	WrapWord
)

// String returns the wrap mode name, or an empty string for an unknown value.
func (w Wrap) String() string {
	switch w {
	case WrapNone:
		return "none"
	case WrapWord:
		return "word"
	}
	return ""
}

// MarshalJSON encodes the wrap mode as its string name and rejects unknown values.
func (w Wrap) MarshalJSON() ([]byte, error) {
	if w.String() == "" {
		return nil, fmt.Errorf("castrum: text: Wrap.MarshalJSON: invalid wrap mode %d", w)
	}
	return json.Marshal(w.String())
}

// UnmarshalJSON decodes "none" or "word" and rejects unknown names.
func (w *Wrap) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	switch s {
	case "none":
		*w = WrapNone
	case "word":
		*w = WrapWord
	default:
		return fmt.Errorf("castrum: text: Wrap.UnmarshalJSON: invalid wrap mode %q", s)
	}
	return nil
}

// AnchorX selects the horizontal point of the text block placed at the local origin.
type AnchorX uint8

const (
	AnchorXCenter AnchorX = iota // AnchorXCenter anchors at the center.
	AnchorXLeft                  // AnchorXLeft anchors at the left edge.
	AnchorXRight                 // AnchorXRight anchors at the right edge.
)

// String returns the horizontal anchor name, or an empty string for an unknown value.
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

// MarshalJSON encodes the horizontal anchor as its string name and rejects unknown values.
func (ax AnchorX) MarshalJSON() ([]byte, error) {
	if ax.String() == "" {
		return nil, fmt.Errorf("castrum: text: AnchorX.MarshalJSON: invalid horizontal anchor %d", ax)
	}
	return json.Marshal(ax.String())
}

// UnmarshalJSON decodes "center", "left", or "right" and rejects unknown names.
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
	default:
		return fmt.Errorf("castrum: text: AnchorX.UnmarshalJSON: invalid horizontal anchor %q", s)
	}
	return nil
}

// AnchorY selects the vertical point of the text block placed at the local origin.
type AnchorY uint8

const (
	AnchorYCenter AnchorY = iota // AnchorYCenter anchors at the center.
	AnchorYTop                   // AnchorYTop anchors at the top edge.
	AnchorYBottom                // AnchorYBottom anchors at the bottom edge.
)

// String returns the vertical anchor name, or an empty string for an unknown value.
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

// MarshalJSON encodes the vertical anchor as its string name and rejects unknown values.
func (ay AnchorY) MarshalJSON() ([]byte, error) {
	if ay.String() == "" {
		return nil, fmt.Errorf("castrum: text: AnchorY.MarshalJSON: invalid vertical anchor %d", ay)
	}
	return json.Marshal(ay.String())
}

// UnmarshalJSON decodes "center", "top", or "bottom" and rejects unknown names.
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
	default:
		return fmt.Errorf("castrum: text: AnchorY.UnmarshalJSON: invalid vertical anchor %q", s)
	}
	return nil
}

const (
	// MaxLineWidth is the largest permitted MaxWidth in pixels.
	MaxLineWidth = 1000
	// MaxLineSpacing is the largest permitted gap between lines in pixels.
	MaxLineSpacing = 100
)
