// Package sprite provides components for drawing textures, sheet regions,
// and single-line text.
//
// Attach a [Sprite] or [Text] and a core.Transform to an entity to draw it
// at the entity's position. The render collector also requires the transform's
// core.PrevTransform, normally added by the entity API.[Style]
// controls the appearance and ordering of primitive and animated visuals.
//
// Components store asset IDs rather than loaded assets. The render collector
// resolves those IDs when needed; validation does not load assets or check
// that they exist. Runtime zero values are valid and draw nothing, while
// authored file content must name an asset.
package sprite

import (
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/visual"
)

// Sprite draws an image centered on the entity's position. Asset names a
// texture when Region is empty, or a sheet document when Region is set.
// The entity's transform applies to the image.
//
// The zero value is valid and draws nothing. Authored file content requires
// an asset; see [Sprite.Authored].
type Sprite struct {
	// Asset is the texture ID, or the sheet document ID when Region is set.
	Asset asset.ID `json:"asset,omitempty"`
	// Region is the sheet region to draw. An empty value selects the whole
	// texture named by Asset.
	Region string `json:"region,omitempty"`
	// Style controls appearance, visibility, and draw order.
	Style visual.Style `json:"style"`
}

// Authored returns an error if Asset is empty. File loading applies this
// requirement in addition to validation; runtime components may omit Asset.
func (s Sprite) Authored() error {
	if s.Asset == "" {
		return errs.Newf("sprite", "Sprite.Authored", "authored sprite requires an asset")
	}
	return nil
}

// Validate returns an error if Style is invalid, Region is set without Asset,
// or a sheet Asset is not a valid file reference. It does not check whether
// the asset or region exists. An empty Asset and Region are valid and draw
// nothing.
func (s Sprite) Validate() error {
	if err := s.Style.Validate(); err != nil {
		return errs.Wrapf("sprite", "Sprite.Validate", err, "style")
	}
	if s.Asset == "" {
		if s.Region != "" {
			// A region names something in a sheet; without an asset it is
			// configuration nonsense, not a drawable.
			return errs.Newf("sprite", "Sprite.Validate", "region %q without an asset", s.Region)
		}
		// Style without a picture: legal, not drawn.
		return nil
	}
	if s.Region == "" {
		return nil
	}
	if err := asset.FileSheet(s.Asset).Validate(); err != nil {
		return errs.Wrapf("sprite", "Sprite.Validate", err, "sheet source")
	}
	return nil
}
