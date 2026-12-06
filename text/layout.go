package text

import (
	"encoding/json"
	"fmt"
	"math"
)

// TextLayout describes paragraph layout options.
type TextLayout struct {
	// Align places each line within the text block.
	Align Align `json:"align"`
	// Wrap selects the line-wrapping mode.
	Wrap Wrap `json:"wrap"`
	// LineSpacing is extra space between lines, in pixels before scaling.
	// It must be finite and between zero and MaxLineSpacing.
	LineSpacing float64 `json:"lineSpacing,omitempty"`
	// MaxWidth is the wrap width in pixels before scaling.
	MaxWidth float64 `json:"maxWidth,omitempty"`
	// AnchorX and AnchorY select the point placed at the entity's position.
	AnchorX AnchorX `json:"anchorX,omitempty"`
	AnchorY AnchorY `json:"anchorY,omitempty"`
}

// Validate checks line spacing and the width required by word wrapping.
func (ts TextLayout) Validate() error {
	if math.IsNaN(ts.LineSpacing) || ts.LineSpacing < 0 || ts.LineSpacing > MaxLineSpacing {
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

// Align specifies the horizontal alignment of lines in a text block.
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

// Wrap specifies how text is wrapped into lines.
type Wrap uint8

const (
	WrapNone Wrap = iota // WrapNone does not wrap at a width.
	WrapWord             // WrapWord wraps at word boundaries.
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

// MarshalJSON encodes the wrap mode as its string name.
func (w Wrap) MarshalJSON() ([]byte, error) {
	return json.Marshal(w.String())
}

// UnmarshalJSON decodes a JSON string.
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
	}
	return nil
}

// AnchorX specifies the horizontal anchor of a text block.
type AnchorX uint8

const (
	AnchorXCenter AnchorX = iota // AnchorXCenter anchors at the center.
	AnchorXLeft                  // AnchorXLeft anchors at the left edge.
	AnchorXRight                 // AnchorXRight anchors at the right edge.
)

// String returns the anchor name, or an empty string for an unknown value.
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

// MarshalJSON encodes the anchor as its string name.
func (ax AnchorX) MarshalJSON() ([]byte, error) {
	return json.Marshal(ax.String())
}

// UnmarshalJSON decodes a JSON string into the anchor.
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

// AnchorY specifies the vertical anchor of a text block.
type AnchorY uint8

const (
	AnchorYCenter AnchorY = iota // AnchorYCenter anchors at the center.
	AnchorYTop                   // AnchorYTop anchors at the top edge.
	AnchorYBottom                // AnchorYBottom anchors at the bottom edge.
)

// String returns the anchor name, or an empty string for an unknown value.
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

// MarshalJSON encodes the anchor as its string name.
func (ay AnchorY) MarshalJSON() ([]byte, error) {
	return json.Marshal(ay.String())
}

// UnmarshalJSON decodes a JSON string into the anchor.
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
	// MaxLineWidth is the largest permitted wrap width in pixels.
	MaxLineWidth = 1000
	// MaxLineSpacing is the largest permitted extra line spacing in pixels.
	MaxLineSpacing = 100
)
