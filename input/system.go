package input

import (
	"github.com/Leonard-Atorough/castrum/core"
)

// NewFrameSystem returns the system that resolves one frame of input into the
// frame view: it reads the snapshot resource and calls [ActionMap.Update].
// castrum.New registers it in Frame.Prepare.
func NewFrameSystem(am *ActionMap) core.SystemFunc {
	return func(ctx *core.Context) {
		snapshot := core.Must(ctx.World.Resource[*Snapshot]())
		am.Update(snapshot, ctx.DeltaTime.Seconds())
	}
}

// NewTickSystem returns the system that delivers the press and release edges
// accumulated since the previous tick by calling [ActionMap.Tick].
// castrum.New registers it in Tick.Prepare so Tick.Update systems read latched
// edges.
func NewTickSystem(am *ActionMap) core.SystemFunc {
	return func(*core.Context) {
		am.Tick()
	}
}
