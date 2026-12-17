package ebitrun

import (
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

func resolveLoader(world *core.World) (*asset.Loader, error) {
	loader, err := world.Resource[*asset.Loader]()
	if err != nil {
		return nil, errs.Wrapf("ebitrun", "resolveLoader", err, "resolve asset loader")
	}
	return loader, nil
}
