package text

import (
	"encoding/json"
	"image/color"
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/sprite"
)

func TestValidate(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		valid := map[string]Text{
			"zero value":   {},
			"no font yet":  {Content: "hi", Size: 16},
			"empty text":   {Font: "f.ttf", Size: 16},
			"with content": {Font: "f.ttf", Content: "score: 1", Size: 16},
			"multiline":    {Font: "f.ttf", Content: "a\nb", Size: 16},
			"max spacing":  {TextLayout: TextLayout{LineSpacing: MaxLineSpacing}},
		}
		for name, x := range valid {
			if err := x.Validate(); err != nil {
				t.Errorf("%s rejected: %v", name, err)
			}
		}
		invalid := map[string]Text{
			"zero size":     {Font: "f.ttf", Content: "hi"},
			"negative size": {Font: "f.ttf", Content: "hi", Size: -16},
			"NaN size":      {Font: "f.ttf", Content: "hi", Size: math.NaN()},
			"NaN spacing":   {TextLayout: TextLayout{LineSpacing: math.NaN()}},
			"+Inf spacing":  {TextLayout: TextLayout{LineSpacing: math.Inf(1)}},
			"-Inf spacing":  {TextLayout: TextLayout{LineSpacing: math.Inf(-1)}},
			"layer over 31": {Font: "f.ttf", Content: "hi", Size: 16, Style: sprite.Style{Layer: 32}},
		}
		for name, x := range invalid {
			if err := x.Validate(); err == nil {
				t.Errorf("%s accepted", name)
			}
		}
	})
}

func TestComputeTextRequiresFont(t *testing.T) {
	if _, err := ComputeText(nil, Text{}); err == nil {
		t.Fatal("ComputeText accepted a nil font")
	}
}

func TestTextLayoutSystemNotImplemented(t *testing.T) {
	var system core.SystemFunc = TextLayoutSystem
	if err := system(&core.Context{World: core.NewWorld()}); err == nil {
		t.Fatal("TextLayoutSystem returned success without computing layouts")
	}
}

func TestWire(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		for name, tc := range map[string]struct {
			value Text
			wire  string
		}{
			"surface": {Text{Font: "fonts/go.ttf", Content: "score: 1", Size: 16}, `{"asset":"fonts/go.ttf","text":"score: 1","textSize":16,"style":{},"textLayout":{"align":0,"wrap":"none"}}`},
			"tinted":  {Text{Font: "fonts/go.ttf", Content: "hi", Size: 16, Style: sprite.Style{Color: &color.RGBA{R: 120, G: 200, B: 255, A: 255}}}, ""},
		} {
			data, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatalf("%s: marshal: %v", name, err)
			}
			if tc.wire != "" && string(data) != tc.wire {
				t.Errorf("%s wire = %s, want %s", name, data, tc.wire)
			}
			var back Text
			if err := json.Unmarshal(data, &back); err != nil {
				t.Fatalf("%s: unmarshal %s: %v", name, data, err)
			}
			if back.Font != tc.value.Font || back.Content != tc.value.Content || back.Size != tc.value.Size || !sameStyle(back.Style, tc.value.Style) {
				t.Errorf("%s round trip = %+v, want %+v", name, back, tc.value)
			}
		}
	})
	t.Run("zero values", func(t *testing.T) {
		var x Text
		json.Unmarshal([]byte(`{}`), &x)
		for name, err := range map[string]error{
			"text": x.Validate(),
		} {
			if err != nil {
				t.Errorf("%s zero value rejected: %v", name, err)
			}
		}
	})
}

func TestAuthored(t *testing.T) {
	for name, tc := range map[string]struct {
		value   AuthoredVal
		wantErr bool
	}{
		"empty text":     {Text{}, true},
		"text with font": {Text{Font: "f.ttf", Size: 4}, false},
	} {
		if err := tc.value.Authored(); (err != nil) != tc.wantErr {
			t.Errorf("%s: Authored() = %v, want error %t", name, err, tc.wantErr)
		}
	}
}

type AuthoredVal interface {
	Authored() error
}

func sameStyle(a, b sprite.Style) bool {
	if (a.Color == nil) != (b.Color == nil) {
		return false
	}
	if a.Color != nil && *a.Color != *b.Color {
		return false
	}
	return a.Outline == b.Outline && a.StrokeWidth == b.StrokeWidth &&
		a.Layer == b.Layer && a.SortOrder == b.SortOrder &&
		a.Hidden == b.Hidden && a.FlipH == b.FlipH && a.FlipV == b.FlipV
}
