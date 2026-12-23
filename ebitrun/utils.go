package ebitrun

import (
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

func resolveLoader(world *core.World) (*asset.Loader, error) {
	loader, ok := world.Resource[*asset.Loader]()
	if !ok {
		return nil, errs.Newf("ebitrun", "resolveLoader", "resolve asset loader resource")
	}
	return loader, nil
}
