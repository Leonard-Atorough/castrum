package text

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
)

// ComputedText holds a text block's local pixel bounds and its lines in reading
// order. On an entity it is maintained by [TextLayoutSystem]; edit [Text]
// rather than the computed lines.
type ComputedText struct {
	// Bounds of the text block relative to the [AnchorX] and [AnchorY] anchors.
	Bounds geom.Rect
	Lines  []TextLine
	inputs layoutInputs
	valid  bool
}

// TextLine holds the text of one laid-out line, without its newline.
type TextLine struct {
	Text string
	// Offset is the line's top-left position in pixels relative to the block anchor.
	Offset geom.Vector2
	// Width is the measured line width in pixels.
	Width float64
}

type layoutInputs struct {
	Content   string
	Font      asset.ID
	Size      float64
	Layout    TextLayout
	FontEpoch uint64
}

// ComputeText lays out src using font, ignoring src.Font and src.Style.
// It requires a non-nil font and a positive, finite size. Newlines preserve
// empty lines, so even empty content measures one line high.
func ComputeText(font *asset.FontData, src Text) (ComputedText, error) {
	if err := validateComputeText(font, src); err != nil {
		return ComputedText{}, err
	}

	lines, blockWidth := measureLines(font, src)
	_, lineHeight := font.Measure(src.Size, "")
	positionLines(lines, blockWidth, lineHeight, src.TextLayout)

	lineCount := float64(len(lines))
	blockHeight := lineCount*lineHeight + (lineCount-1)*src.TextLayout.LineSpacing

	anchorOffset := anchorBlock(blockHeight, blockWidth, src.TextLayout, lines)

	bounds := geom.Rect{
		Min: anchorOffset,
		Max: anchorOffset.Add(geom.Vector2{X: blockWidth, Y: blockHeight}),
	}

	return ComputedText{
		Lines:  lines,
		Bounds: bounds,
	}, nil
}

func validateComputeText(font *asset.FontData, src Text) error {
	if font == nil {
		return errors.New("text: no font")
	}
	if src.Size <= 0 || math.IsNaN(src.Size) || math.IsInf(src.Size, 0) {
		return errors.New("text: size must be positive and finite")
	}
	if strings.Contains(src.Content, "\r") {
		return errors.New("text: carriage returns are not supported; use \\n")
	}
	if src.TextLayout.Wrap != WrapNone && src.TextLayout.Wrap != WrapWord {
		return fmt.Errorf("text: unknown wrap mode %d", src.TextLayout.Wrap)
	}
	if src.TextLayout.Wrap == WrapWord &&
		(src.TextLayout.MaxWidth <= 0 || math.IsNaN(src.TextLayout.MaxWidth) || math.IsInf(src.TextLayout.MaxWidth, 0)) {
		return errors.New("text: wrap width must be positive and finite")
	}
	if err := src.TextLayout.Validate(); err != nil {
		return fmt.Errorf("text: layout: %w", err)
	}
	return nil
}

func measureLines(font *asset.FontData, src Text) ([]TextLine, float64) {
	paragraphs := strings.Split(src.Content, "\n")
	var lines []TextLine
	var blockWidth float64
	if src.TextLayout.Wrap == WrapNone {
		for _, p := range paragraphs {
			width, _ := font.Measure(src.Size, p)
			lines = append(lines, TextLine{Text: p, Width: width})
			if width > blockWidth {
				blockWidth = width
			}
		}
	} else {
		for _, p := range paragraphs {
			lines, blockWidth = wrapParagraph(font, src.Size, src.TextLayout.MaxWidth, p, lines, blockWidth)
		}
	}
	return lines, blockWidth
}

func wrapParagraph(font *asset.FontData, size, maxWidth float64, paragraph string, lines []TextLine, blockWidth float64) ([]TextLine, float64) {
	current := ""
	currentWidth := 0.0
	for start := 0; start < len(paragraph); {
		word, end := nextWord(paragraph, start)
		start = end
		candidate := current + word
		width, _ := font.Measure(size, candidate)
		if width > maxWidth && current != "" {
			lines = append(lines, TextLine{Text: current, Width: currentWidth})
			current = strings.TrimLeftFunc(word, unicode.IsSpace)
			currentWidth, _ = font.Measure(size, current)
		} else {
			current = candidate
			currentWidth = width
		}
		if currentWidth > blockWidth {
			blockWidth = currentWidth
		}
	}
	if current != "" || paragraph == "" {
		lines = append(lines, TextLine{Text: current, Width: currentWidth})
	}
	return lines, blockWidth
}

func nextWord(paragraph string, start int) (string, int) {
	end := start
	for end < len(paragraph) {
		r, n := utf8.DecodeRuneInString(paragraph[end:])
		if !unicode.IsSpace(r) {
			break
		}
		end += n
	}
	for end < len(paragraph) {
		r, n := utf8.DecodeRuneInString(paragraph[end:])
		if unicode.IsSpace(r) {
			break
		}
		end += n
	}
	return paragraph[start:end], end
}

func positionLines(lines []TextLine, blockWidth, lineHeight float64, layout TextLayout) {
	for i := range lines {
		lines[i].Offset.Y = float64(i) * (lineHeight + layout.LineSpacing)
		switch layout.Align {
		case AlignLeft:
			lines[i].Offset.X = 0
		case AlignCenter:
			lines[i].Offset.X = (blockWidth - lines[i].Width) / 2
		case AlignRight:
			lines[i].Offset.X = blockWidth - lines[i].Width
		}
	}
}

func anchorBlock(blockHeight, blockWidth float64, layout TextLayout, lines []TextLine) geom.Vector2 {
	xOffset := 0.0
	yOffset := 0.0
	switch layout.AnchorX {
	case AnchorXLeft:
		xOffset = 0
	case AnchorXCenter:
		xOffset = -blockWidth / 2
	case AnchorXRight:
		xOffset = -blockWidth
	}
	switch layout.AnchorY {
	case AnchorYTop:
		yOffset = 0
	case AnchorYCenter:
		yOffset = -blockHeight / 2
	case AnchorYBottom:
		yOffset = -blockHeight
	}
	for i := range lines {
		lines[i].Offset.X += xOffset
		lines[i].Offset.Y += yOffset
	}
	return geom.Vector2{X: xOffset, Y: yOffset}
}
