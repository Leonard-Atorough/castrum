package visual

import (
	"github.com/Leonard-Atorough/castrum/errs"
)

// Blend selects how a sprite is blended with the background.
type Blend int

const (
	// BlendNormal draws the source over the destination.
	BlendNormal Blend = iota
	// BlendAdditive adds the source to the destination.
	BlendAdditive
	// BlendScreen inverts, multiplies with the inverted destination, then
	// inverts again.
	BlendScreen
)

func (b Blend) String() string {
	switch b {
	case BlendNormal:
		return "BlendNormal"
	case BlendAdditive:
		return "BlendAdditive"
	case BlendScreen:
		return "BlendScreen"
	default:
		return "Unknown"
	}
}

// IsValid reports whether b is a supported blend mode.
func (b Blend) IsValid() bool {
	switch b {
	case BlendNormal, BlendAdditive, BlendScreen:
		return true
	default:
		return false
	}
}

// MarshalJSON encodes b as its symbolic name.
func (b Blend) MarshalJSON() ([]byte, error) {
	if !b.IsValid() {
		return nil, errs.Newf("visual", "Blend.MarshalJSON", "invalid blend mode: %d", b)
	}
	return []byte(`"` + b.String() + `"`), nil
}

// UnmarshalJSON decodes a symbolic blend mode.
func (b *Blend) UnmarshalJSON(data []byte) error {
	str := string(data)
	switch str {
	case `"BlendNormal"`:
		*b = BlendNormal
	case `"BlendAdditive"`:
		*b = BlendAdditive
	case `"BlendScreen"`:
		*b = BlendScreen
	default:
		return errs.Newf("visual", "Blend.UnmarshalJSON", "invalid blend mode: %s", str)
	}
	return nil
}

// Filter selects how a sprite texture is sampled.
type Filter int

const (
	// FilterNearest uses the nearest texel.
	FilterNearest Filter = iota
	// FilterLinear interpolates between texels.
	FilterLinear
)

func (f Filter) String() string {
	switch f {
	case FilterNearest:
		return "FilterNearest"
	case FilterLinear:
		return "FilterLinear"
	default:
		return "Unknown"
	}
}

// IsValid reports whether f is a supported filtering mode.
func (f Filter) IsValid() bool {
	switch f {
	case FilterNearest, FilterLinear:
		return true
	default:
		return false
	}
}

func (f Filter) MarshalJSON() ([]byte, error) {
	if !f.IsValid() {
		return nil, errs.Newf("visual", "Filter.MarshalJSON", "invalid filter mode: %d", f)
	}
	return []byte(`"` + f.String() + `"`), nil
}

func (f *Filter) UnmarshalJSON(data []byte) error {
	str := string(data)
	switch str {
	case `"FilterNearest"`:
		*f = FilterNearest
	case `"FilterLinear"`:
		*f = FilterLinear
	default:
		return errs.Newf("visual", "Filter.UnmarshalJSON", "invalid filter mode: %s", str)
	}
	return nil
}
