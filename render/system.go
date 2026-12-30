package render

import (
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// CameraTrackingSystemRef names the camera tracking system in Tick.Resolve.
const CameraTrackingSystemRef = "engine.camera-follow"

type cameraTrackingSystem struct {
	query *core.Query2[Camera, core.Transform]
}

// NewCameraTrackingSystem returns a system that moves cameras toward their
// [Camera.Follow] targets in world space. Cameras without a transform or a
// valid target with a transform are skipped. [Camera.FollowSmoothing] and
// [Camera.FollowEase] control the approach.
//
// The game registers it in Tick.Resolve under [CameraTrackingSystemRef],
// before transform propagation.
func NewCameraTrackingSystem() core.System {
	return &cameraTrackingSystem{}
}

func (s *cameraTrackingSystem) Init(w *core.World) {
	s.query = core.NewQuery2[Camera, core.Transform](w)
}

func (s *cameraTrackingSystem) Run(ctx *core.Context) {
	world := ctx.World
	dt := ctx.DeltaTime.Seconds()
	for e, row := range s.query.Where(func(_ core.Entity, cam *Camera, _ *core.Transform) bool {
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
			if parentWorld, ok := core.WorldMatrix(world, p.Entity); ok {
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
		if err := core.ValidateComponent(*transform); err != nil {
			panic(errs.Wrapf("render", "CameraFollowSystem", err, "camera follow: entity %d: store transform", e.ID()))
		}
		e.SetComponent(world, *transform)
	}
}
