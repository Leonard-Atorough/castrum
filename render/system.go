package render

import (
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// CameraFollowSystemName is the name of the engine's camera follow system.
const CameraFollowSystemName = "engine.camera-follow"

// CameraFollowSystem moves cameras with [Camera.Follow] set toward their
// targets in world space. It reads the camera's and target's
// [core.WorldTransform] and writes the camera's local [core.Transform]
// position. The engine runs it in Tick.Resolve after transform propagation;
// when scheduling it manually, propagate transforms before calling it.
//
// [Camera.FollowSmoothing] and [Camera.FollowEase] control the approach using
// ctx.DeltaTime. When smoothing is disabled or the tick duration is
// nonpositive, the camera snaps to the target.
//
// Cameras without a world transform, or whose target is missing or has no
// world transform, are skipped. For a camera with a live parent, the result
// is converted to the parent's local space if its world transform is
// invertible; otherwise the world-space result is used as the local position.
// Non-finite results are skipped. The system returns an error if storing a
// camera transform fails; updates to earlier cameras remain applied.
func CameraFollowSystem(ctx *core.Context) error {
	world := ctx.World
	dt := ctx.DeltaTime.Seconds()
	for e, row := range core.NewQuery2[Camera, core.Transform](world).
		Where(func(_ core.Entity, cam *Camera, _ *core.Transform) bool {
			return cam.Follow != core.Entity{}
		}).Execute() {
		cam, transform := row.A, row.B
		if !cam.Follow.HasComponent[core.Transform](world) {
			continue
		}
		targetWorld, ok := core.WorldMatrix(world, cam.Follow)
		if !ok {
			continue
		}
		targetPos := targetWorld.MapPoint(geom.Vector2{})
		camWorld, _ := core.WorldMatrix(world, e)
		camPos := camWorld.MapPoint(geom.Vector2{})
		position := targetPos
		if cam.FollowSmoothing > 0 && !math.IsNaN(cam.FollowSmoothing) && dt > 0 {
			fraction := min(dt/cam.FollowSmoothing, 1)
			t := 1 - math.Exp(-fraction)
			if ease, ok := geom.EaseByName(cam.FollowEase); ok {
				t = ease(fraction)
			}
			position = camPos.Add(targetPos.Sub(camPos).Mul(t))
		}
		if p, ok := e.Component[core.Parent](world); ok && world.HasEntity(p.Entity) {
			if parentWorld, ok := p.Entity.Component[core.WorldTransform](world); ok {
				if inv, ok := geom.Transformation2D(parentWorld).Inverse(); ok {
					position = inv.MapPoint(position)
				}
			}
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
