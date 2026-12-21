package render

import (
	"math"
	"testing"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

func followScene(t *testing.T, cam Camera, cameraPos, targetPos geom.Vector2) (*core.World, core.Entity, core.Entity) {
	t.Helper()
	w := core.NewWorld()
	target := w.NewEntity(core.Transform{Position: targetPos})
	cam.Follow = target
	camera := w.NewEntity(cam, core.Transform{Position: cameraPos})
	return w, camera, target
}

func cameraPosition(t *testing.T, w *core.World, e core.Entity) geom.Vector2 {
	t.Helper()
	tr, ok := e.Component[core.Transform](w)
	if !ok {
		t.Fatalf("entity %d has no Transform", e.ID())
	}
	return tr.Position
}

func TestCameraFollowSnap(t *testing.T) {
	w, camera, _ := followScene(t,
		Camera{Primary: true}, // zero smoothing snaps
		geom.Vector2{X: 0, Y: 0}, geom.Vector2{X: 100, Y: 50})
	ctx := &core.Context{World: w, DeltaTime: 16 * time.Millisecond}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 100, Y: 50}) {
		t.Fatalf("snap: got %v, want target", got)
	}
}

func TestCameraFollowSmoothing(t *testing.T) {
	const tau = 0.1 // seconds
	w, camera, target := followScene(t,
		Camera{Primary: true, FollowSmoothing: tau},
		geom.Vector2{X: 0, Y: 0}, geom.Vector2{X: 100, Y: 0})
	dt := 100 * time.Millisecond // one tick = tau
	ctx := &core.Context{World: w, DeltaTime: dt}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	want := 100 * (1 - math.Exp(-1))
	if got := cameraPosition(t, w, camera); math.Abs(got.X-want) > 1e-9 || got.Y != 0 {
		t.Fatalf("smooth: got %v, want ~(%.6f, 0)", got, want)
	}
	// A second tick halves the remaining distance again.
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	want2 := want + (100-want)*(1-math.Exp(-1))
	if got := cameraPosition(t, w, camera); math.Abs(got.X-want2) > 1e-9 {
		t.Fatalf("second tick: got %v, want %.6f", got, want2)
	}
	// The target moves; the camera keeps tracking it.
	target.SetComponent(w, core.Transform{Position: geom.Vector2{X: -50, Y: 20}})
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	got := cameraPosition(t, w, camera)
	if got.X >= want2 || got.Y <= 0 {
		t.Fatalf("camera did not move toward new target: got %v", got)
	}
}

func TestCameraFollowEase(t *testing.T) {
	const tau = 0.1
	// easeOutQuad(0.5) = 1-(1-0.5)^2 = 0.75; dt = tau/2 gives fraction 0.5.
	w, camera, _ := followScene(t,
		Camera{Primary: true, FollowSmoothing: tau, FollowEase: "easeOutQuad"},
		geom.Vector2{X: 0, Y: 0}, geom.Vector2{X: 100, Y: 0})
	ctx := &core.Context{World: w, DeltaTime: 50 * time.Millisecond}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); math.Abs(got.X-75) > 1e-9 || got.Y != 0 {
		t.Fatalf("easeOutQuad: got %v, want (75, 0)", got)
	}
}

func TestCameraFollowEaseClampsLongTick(t *testing.T) {
	// A tick longer than tau clamps to fraction 1: even easeInQuad covers the
	// full remaining distance instead of overshooting.
	w, camera, _ := followScene(t,
		Camera{Primary: true, FollowSmoothing: 0.1, FollowEase: "easeInQuad"},
		geom.Vector2{X: 0, Y: 0}, geom.Vector2{X: 100, Y: 0})
	ctx := &core.Context{World: w, DeltaTime: time.Second}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 100, Y: 0}) {
		t.Fatalf("clamped tick: got %v, want target", got)
	}
}

func TestCameraFollowMissingTargetKeepsPosition(t *testing.T) {
	w, camera, target := followScene(t,
		Camera{Primary: true, FollowSmoothing: 0.1},
		geom.Vector2{X: 7, Y: 8}, geom.Vector2{X: 100, Y: 0})
	ctx := &core.Context{World: w, DeltaTime: 16 * time.Millisecond}
	// Target without a Transform: camera stays put.
	target.RemoveComponent[core.Transform](w)
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 7, Y: 8}) {
		t.Fatalf("missing transform: got %v, want unchanged", got)
	}
	// Despawned target: camera still stays put, no error.
	w.DestroyEntity(target)
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 7, Y: 8}) {
		t.Fatalf("despawned target: got %v, want unchanged", got)
	}
}

func TestCameraFollowIgnoresCamerasWithoutTarget(t *testing.T) {
	w := core.NewWorld()
	camera := w.NewEntity(Camera{Primary: true}, core.Transform{Position: geom.Vector2{X: 3, Y: 4}})
	ctx := &core.Context{World: w, DeltaTime: 16 * time.Millisecond}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 3, Y: 4}) {
		t.Fatalf("no Follow set: got %v, want unchanged", got)
	}
}

func TestCameraFollowRejectsNonFiniteResult(t *testing.T) {
	w, camera, target := followScene(t,
		Camera{Primary: true},
		geom.Vector2{X: 0, Y: 0}, geom.Vector2{X: 100, Y: 0})
	target.SetComponent(w, core.Transform{Position: geom.Vector2{X: math.Inf(1), Y: 0}})
	ctx := &core.Context{World: w, DeltaTime: 16 * time.Millisecond}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 0, Y: 0}) {
		t.Fatalf("non-finite target: got %v, want unchanged", got)
	}
}

func TestCameraFollowThroughTransformlessParent(t *testing.T) {
	w := core.NewWorld()
	grandparent := w.NewEntity(core.Transform{Position: geom.Vector2{X: 50, Y: 0}})
	mid := w.NewEntity() // transformless intermediate
	mid.AddParent(w, grandparent, false)
	target := w.NewEntity(core.Transform{Position: geom.Vector2{X: 100, Y: 0}})
	camera := w.NewEntity(Camera{Primary: true, Follow: target}, core.Transform{Position: geom.Vector2{}})
	camera.AddParent(w, mid, false)

	ctx := &core.Context{World: w, DeltaTime: 16 * time.Millisecond}
	if err := CameraFollowSystem(ctx); err != nil {
		t.Fatal(err)
	}
	// World target (100, 0) through grandparent world (50, 0) is local (50, 0).
	if got := cameraPosition(t, w, camera); got != (geom.Vector2{X: 50, Y: 0}) {
		t.Fatalf("parented snap: got %v, want (50, 0)", got)
	}
}
