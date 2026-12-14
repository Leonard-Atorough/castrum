package visual

import (
	"encoding/json"
	"math"
	"testing"
)

func TestBlendJSON(t *testing.T) {
	tests := []struct {
		name string
		mode Blend
		wire string
	}{
		{"normal", BlendNormal, `"BlendNormal"`},
		{"additive", BlendAdditive, `"BlendAdditive"`},
		{"screen", BlendScreen, `"BlendScreen"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.mode)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if string(data) != tc.wire {
				t.Fatalf("Marshal() = %s, want %s", data, tc.wire)
			}

			var got Blend
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if got != tc.mode {
				t.Errorf("Unmarshal() = %v, want %v", got, tc.mode)
			}
		})
	}

	for _, mode := range []Blend{Blend(-1), Blend(3)} {
		if _, err := json.Marshal(mode); err == nil {
			t.Errorf("Marshal(%d) succeeded, want error", mode)
		}
	}
	for _, wire := range []string{`"blendNormal"`, `"BlendMultiply"`, `1`, `null`} {
		var got Blend
		if err := json.Unmarshal([]byte(wire), &got); err == nil {
			t.Errorf("Unmarshal(%s) succeeded, want error", wire)
		}
	}
}

func TestFilterJSON(t *testing.T) {
	tests := []struct {
		name string
		mode Filter
		wire string
	}{
		{"nearest", FilterNearest, `"FilterNearest"`},
		{"linear", FilterLinear, `"FilterLinear"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.mode)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if string(data) != tc.wire {
				t.Fatalf("Marshal() = %s, want %s", data, tc.wire)
			}

			var got Filter
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if got != tc.mode {
				t.Errorf("Unmarshal() = %v, want %v", got, tc.mode)
			}
		})
	}

	for _, mode := range []Filter{Filter(-1), Filter(2)} {
		if _, err := json.Marshal(mode); err == nil {
			t.Errorf("Marshal(%d) succeeded, want error", mode)
		}
	}
	for _, wire := range []string{`"filterNearest"`, `"FilterPixelated"`, `1`, `null`} {
		var got Filter
		if err := json.Unmarshal([]byte(wire), &got); err == nil {
			t.Errorf("Unmarshal(%s) succeeded, want error", wire)
		}
	}
}

func TestStyleValidate(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		want  bool
	}{
		{name: "zero value"},
		{name: "maximum layer", style: Style{Layer: 31}},
		{name: "outline", style: Style{Outline: true, StrokeWidth: 1}},
		{name: "negative layer", style: Style{Layer: 32}, want: true},
		{name: "negative stroke width", style: Style{StrokeWidth: -1}, want: true},
		{name: "NaN stroke width", style: Style{StrokeWidth: math.NaN()}, want: true},
		{name: "infinite stroke width", style: Style{StrokeWidth: math.Inf(1)}, want: true},
		{name: "outline without width", style: Style{Outline: true}, want: true},
		{name: "unknown blend", style: Style{Blend: Blend(99)}, want: true},
		{name: "unknown filter", style: Style{Filter: Filter(99)}, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.style.Validate()
			if (err != nil) != tc.want {
				t.Errorf("Validate() error = %v, want error %t", err, tc.want)
			}
		})
	}
}
