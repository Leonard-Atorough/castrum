package input

import (
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

// NewFrameSystem returns the updater that resolves one frame of
// input into the frame view: it reads the snapshot resource and calls
// [ActionMap.Update]. castrum.New registers it in Frame.Prepare.
//
// It returns an error if the snapshot resource is not registered.
func NewFrameSystem(am *ActionMap) core.SystemFunc {
	return func(ctx *core.Context) error {
		snapshot, err := ctx.World.Resource[*Snapshot]()
		if err != nil {
			return errs.Wrapf("input", "NewFrameSystem", err, "frame system: resolve snapshot")
		}
		am.Update(snapshot, ctx.DeltaTime.Seconds())
		return nil
	}
}

// NewTickSystem returns the updater that delivers the press and
// release edges accumulated since the previous tick by calling
// [ActionMap.Tick]. castrum.New registers it in Tick.Prepare
// so Tick.Update systems read latched edges.
func NewTickSystem(am *ActionMap) core.SystemFunc {
	return func(*core.Context) error {
		am.Tick()
		return nil
	}
}
