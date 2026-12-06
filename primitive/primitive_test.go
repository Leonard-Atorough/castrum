package primitive

import (
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

func TestValidate(t *testing.T) {
	for name, tc := range map[string]struct {
		value interface{ Validate() error }
		valid bool
	}{
		"rectangle":           {Rectangle{Size: geom.Vector2{X: 2, Y: 3}}, true},
		"ellipse":             {Ellipse{Radii: geom.Vector2{X: 2, Y: 3}}, true},
		"line":                {Line{To: geom.Vector2{X: 1}}, true},
		"empty rectangle":     {Rectangle{}, false},
		"negative rectangle":  {Rectangle{Size: geom.Vector2{X: -1, Y: 5}}, false},
		"nonfinite rectangle": {Rectangle{Size: geom.Vector2{X: math.NaN(), Y: 5}}, false},
		"empty ellipse":       {Ellipse{}, false},
		"nonfinite ellipse":   {Ellipse{Radii: geom.Vector2{X: 5, Y: math.Inf(1)}}, false},
		"empty line":          {Line{}, false},
		"nonfinite line":      {Line{To: geom.Vector2{X: math.NaN()}}, false},
		"invalid style": {
			Rectangle{Size: geom.Vector2{X: 5, Y: 5}, Style: sprite.Style{Layer: 32}},
			false,
		},
	} {
		if err := tc.value.Validate(); (err == nil) != tc.valid {
			t.Errorf("%s: Validate() = %v, valid %t", name, err, tc.valid)
		}
	}
}
