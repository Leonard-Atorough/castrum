package text

import (
	"bytes"
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
	"golang.org/x/image/font/gofont/goregular"
)

func testFont(t *testing.T) *asset.FontData {
	t.Helper()
	font, err := asset.NewCodecs().Decode[asset.FontData](bytes.NewReader(goregular.TTF), asset.FormatTTF)
	if err != nil {
		t.Fatal(err)
	}
	return &font
}

func TestComputeTextLines(t *testing.T) {
	font := testFont(t)
	const size = 20
	helloWidth, _ := font.Measure(size, "hello")
	fullWidth, _ := font.Measure(size, "hello world")
	_, lineHeight := font.Measure(size, "")

	tests := []struct {
		name    string
		content string
		layout  TextLayout
		want    []string
	}{
		{"explicit breaks", "a\n\nb\n", TextLayout{}, []string{"a", "", "b", ""}},
		{"exact fit", "hello world", TextLayout{Wrap: WrapWord, MaxWidth: fullWidth}, []string{"hello world"}},
		{"wrapped words", "hello world", TextLayout{Wrap: WrapWord, MaxWidth: helloWidth}, []string{"hello", "world"}},
		{"unicode whitespace", "hi\u2003there", TextLayout{Wrap: WrapWord, MaxWidth: helloWidth}, []string{"hi", "there"}},
		{"whitespace and empty paragraphs", "hi  there\t!\n\n end ", TextLayout{Wrap: WrapWord, MaxWidth: helloWidth}, []string{"hi", "there", "!", "", " end"}},
		{"oversized words", "longword next", TextLayout{Wrap: WrapWord, MaxWidth: 1}, []string{"longword", "next"}},
		{"explicit indentation", "  hi\n  there", TextLayout{Wrap: WrapWord, MaxWidth: 1}, []string{"  hi", "  there"}},
		{"internal whitespace", "hi  there", TextLayout{Wrap: WrapWord, MaxWidth: 1000}, []string{"hi  there"}},
		{"whitespace-only paragraph", "\n \n", TextLayout{Wrap: WrapWord, MaxWidth: 1}, []string{"", " ", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.layout.AnchorX = AnchorXLeft
			tt.layout.AnchorY = AnchorYTop
			got, err := ComputeText(font, Text{Content: tt.content, Size: size, TextLayout: tt.layout})
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Lines) != len(tt.want) {
				t.Fatalf("got %d lines: %+v; want %q", len(got.Lines), got.Lines, tt.want)
			}
			var blockWidth float64
			for i, line := range got.Lines {
				if line.Text != tt.want[i] {
					t.Errorf("line %d = %q, want %q", i, line.Text, tt.want[i])
				}
				width, _ := font.Measure(size, line.Text)
				if line.Width != width {
					t.Errorf("line %d width = %v, want %v", i, line.Width, width)
				}
				if width > blockWidth {
					blockWidth = width
				}
				if line.Offset.Y != float64(i)*lineHeight {
					t.Errorf("line %d offset Y = %v, want %v", i, line.Offset.Y, float64(i)*lineHeight)
				}
			}
			if got.Bounds.Width() != blockWidth {
				t.Errorf("block width = %v, want %v", got.Bounds.Width(), blockWidth)
			}
		})
	}
}

func TestComputeTextInvalidInputs(t *testing.T) {
	font := testFont(t)
	if _, err := ComputeText(nil, Text{Size: 20}); err == nil {
		t.Error("nil font accepted")
	}
	for name, src := range map[string]Text{
		"zero size":       {},
		"nonfinite size":  {Size: math.NaN()},
		"carriage return": {Size: 20, Content: "a\rb"},
		"NaN spacing":     {Size: 20, Content: "a\nb", TextLayout: TextLayout{LineSpacing: math.NaN()}},
		"missing width":   {Size: 20, TextLayout: TextLayout{Wrap: WrapWord}},
		"nonfinite width": {Size: 20, TextLayout: TextLayout{
			Wrap: WrapWord, MaxWidth: math.Inf(1),
		}},
		"unknown wrap": {Size: 20, TextLayout: TextLayout{Wrap: Wrap(99)}},
	} {
		if _, err := ComputeText(font, src); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestComputeTextAlignmentAndSpacing(t *testing.T) {
	font := testFont(t)
	const size = 20
	wide, lineHeight := font.Measure(size, "wide")
	narrow, _ := font.Measure(size, "i")
	for _, wrap := range []Wrap{WrapNone, WrapWord} {
		for _, tc := range []struct {
			name  string
			align Align
			wantX float64
		}{
			{"left", AlignLeft, 0},
			{"center", AlignCenter, (wide - narrow) / 2},
			{"right", AlignRight, wide - narrow},
		} {
			t.Run(wrap.String()+"/"+tc.name, func(t *testing.T) {
				got, err := ComputeText(font, Text{
					Content: "wide\ni",
					Size:    size,
					TextLayout: TextLayout{
						Wrap: wrap, MaxWidth: 1000, Align: tc.align, LineSpacing: 4,
						AnchorX: AnchorXLeft, AnchorY: AnchorYTop,
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Lines) != 2 {
					t.Fatalf("got %d lines, want 2", len(got.Lines))
				}
				if got.Lines[0].Offset.X != 0 || got.Lines[1].Offset.X != tc.wantX {
					t.Errorf("X offsets = %v, %v; want 0, %v", got.Lines[0].Offset.X, got.Lines[1].Offset.X, tc.wantX)
				}
				if got.Lines[1].Offset.Y != lineHeight+4 {
					t.Errorf("second Y offset = %v, want %v", got.Lines[1].Offset.Y, lineHeight+4)
				}
			})
		}
	}
}

func TestComputeTextAnchors(t *testing.T) {
	font := testFont(t)
	const size = 20
	width, lineHeight := font.Measure(size, "wide")
	narrowWidth, _ := font.Measure(size, "i")
	height := 2*lineHeight + 4
	for _, horizontal := range []struct {
		name   string
		anchor AnchorX
		shift  float64
	}{
		{"left", AnchorXLeft, 0},
		{"center", AnchorXCenter, -width / 2},
		{"right", AnchorXRight, -width},
	} {
		for _, vertical := range []struct {
			name   string
			anchor AnchorY
			shift  float64
		}{
			{"top", AnchorYTop, 0},
			{"center", AnchorYCenter, -height / 2},
			{"bottom", AnchorYBottom, -height},
		} {
			t.Run(horizontal.name+"/"+vertical.name, func(t *testing.T) {
				got, err := ComputeText(font, Text{
					Content: "wide\ni",
					Size:    size,
					TextLayout: TextLayout{
						Align: AlignCenter, LineSpacing: 4,
						AnchorX: horizontal.anchor, AnchorY: vertical.anchor,
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				wantBounds := geom.Rect{
					Min: geom.Vector2{X: horizontal.shift, Y: vertical.shift},
					Max: geom.Vector2{X: horizontal.shift + width, Y: vertical.shift + height},
				}
				if got.Bounds != wantBounds {
					t.Errorf("bounds = %+v, want %+v", got.Bounds, wantBounds)
				}
				if len(got.Lines) != 2 {
					t.Fatalf("got %d lines, want 2", len(got.Lines))
				}
				wantFirst := geom.Vector2{X: horizontal.shift, Y: vertical.shift}
				wantSecond := geom.Vector2{
					X: horizontal.shift + (width-narrowWidth)/2,
					Y: vertical.shift + lineHeight + 4,
				}
				if got.Lines[0].Offset != wantFirst || got.Lines[1].Offset != wantSecond {
					t.Errorf("line offsets = %v, %v; want %v, %v",
						got.Lines[0].Offset, got.Lines[1].Offset, wantFirst, wantSecond)
				}
			})
		}
	}
}
