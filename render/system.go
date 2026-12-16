package render

import (
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// CameraFollowSystemName is the name of the engine's camera follow system.
const CameraFollowSystemName = "engine.camera-follow"

// CameraFollowSystem moves each camera with [Camera.Follow] set toward its
// target's position. The engine registers it last in [core.PhaseFixed], after
// movement systems, so cameras track this tick's final target position; the
// prev-transform capture and render interpolation keep the motion smooth.
//
// With [Camera.FollowSmoothing] > 0 the approach per tick is frame-rate
// independent: an exponential 1-exp(-dt/τ) by default, or [Camera.FollowEase]
// applied to the clamped fraction dt/τ. Otherwise the camera snaps. A target
// that no longer exists or has no [core.Transform] leaves the camera at its
// last position.
func CameraFollowSystem(ctx *core.Context) error {
	world := ctx.World
	dt := ctx.DeltaTime.Seconds()
	for e, row := range core.NewQuery2[Camera, core.Transform](world).
		Where(func(_ core.Entity, cam *Camera, _ *core.Transform) bool {
			return cam.Follow != core.Entity{}
		}).Execute() {
		cam, transform := row.A, row.B
		target, ok := cam.Follow.Component[core.Transform](world)
		if !ok {
			continue
		}
		position := target.Position
		if cam.FollowSmoothing > 0 && !math.IsNaN(cam.FollowSmoothing) && dt > 0 {
			fraction := min(dt/cam.FollowSmoothing, 1)
			t := 1 - math.Exp(-fraction)
			if ease, ok := geom.EaseByName(cam.FollowEase); ok {
				t = ease(fraction)
			}
			position = transform.Position.Add(target.Position.Sub(transform.Position).Mul(t))
		}
		if math.IsNaN(position.X) || math.IsInf(position.X, 0) ||
			math.IsNaN(position.Y) || math.IsInf(position.Y, 0) {
			continue
		}
		transform.Position = position
		if err := e.TrySetComponent(world, *transform); err != nil {
			return errs.Wrapf("render", "CameraFollowSystem", err, "camera follow: entity %d: store transform", e.ID())
		}
	}
	return nil
}
