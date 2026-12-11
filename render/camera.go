package render

import (
	"fmt"
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

// Camera defines the framing of a camera entity.
//
// Its [core.Transform] supplies the position, rotation, and uniform zoom;
// zero scale components mean 1. [Collector.Collect] writes the resolved
// framing to the selected camera component. Framing methods report false
// until the component has received a framing; copies retain their previous
// framing.
type Camera struct {
	// Primary marks this camera as eligible for rendering.
	Primary bool
	// Anchor is the viewport point the camera's position maps to: (0,0)
	// is the center and (-0.5,-0.5) is the top-left corner.
	Anchor geom.Vector2
	// Bounds limits the camera view to a world-space rectangle. An empty
	// rectangle means the view is unbounded.
	Bounds geom.Rect
	// Follow makes [CameraFollowSystem] track another entity's position
	// each fixed tick. The zero value disables following.
	Follow core.Entity
	// FollowSmoothing is the smoothing time constant in seconds. A value <= 0
	// or NaN snaps to the target; a nonpositive tick duration also snaps.
	FollowSmoothing float64
	// FollowEase names the geom ease that shapes the per-tick approach, as
	// listed by [geom.EaseByName]. It maps min(dt/FollowSmoothing, 1) to the
	// fraction of the remaining distance covered. An empty string uses
	// 1-exp(-min(dt/FollowSmoothing, 1)).
	FollowEase string

	// The collector writes the resolved framing into the component.
	position  geom.Vector2
	zoom      float64
	rotation  float64
	viewportW int
	viewportH int
	framed    bool
}

// NewCamera creates a camera entity in w at position with the given zoom.
// A zoom of zero means 1. It returns an error if cam is invalid, zoom is
// negative or non-finite, or the entity cannot be created.
func NewCamera(w *core.World, cam Camera, position geom.Vector2, zoom float64) (core.Entity, error) {
	if err := cam.Validate(); err != nil {
		return core.Entity{}, err
	}
	if zoom < 0 || math.IsNaN(zoom) || math.IsInf(zoom, 0) {
		return core.Entity{}, fmt.Errorf("castrum: render: NewCamera: camera zoom must be finite and not negative, got %v", zoom)
	}
	if zoom == 0 {
		zoom = 1
	}
	return w.NewEntity(
		cam,
		core.Transform{Position: position, Scale: geom.Vector2{X: zoom, Y: zoom}},
	)
}

func (c *Camera) fold(position geom.Vector2, zoom, rotation float64, width, height int) {
	c.position = position
	c.zoom = zoom
	c.rotation = rotation
	c.viewportW = width
	c.viewportH = height
	c.framed = true
}

// Framed reports whether the camera has received framing.
func (c Camera) Framed() bool {
	return c.framed
}

// ScreenToWorld converts a point on the collected viewport to world coordinates
// without rounding.
func (c Camera) ScreenToWorld(screen geom.Vector2) (geom.Vector2, bool) {
	if !c.framed {
		return geom.Vector2{}, false
	}
	d := screen.Sub(anchorOffset(c.Anchor, c.viewportW, c.viewportH)).Div(c.zoom).Rotate(c.rotation)
	return d.Add(c.position), true
}

// WorldToScreen projects a world-space point onto the collected viewport,
// rounded to the nearest pixel.
func (c Camera) WorldToScreen(world geom.Vector2) (geom.Vector2, bool) {
	if !c.framed {
		return geom.Vector2{}, false
	}
	d := world.Sub(c.position).Rotate(-c.rotation)
	p := d.Mul(c.zoom).Add(anchorOffset(c.Anchor, c.viewportW, c.viewportH))
	return geom.Vector2{X: math.Round(p.X), Y: math.Round(p.Y)}, true
}

// VisibleRect returns the axis-aligned world-space rectangle enclosing the view.
// For a rotated view, the rectangle includes areas outside the view.
func (c Camera) VisibleRect() (geom.Rect, bool) {
	if !c.framed {
		return geom.Rect{}, false
	}
	offset, half := c.viewGeometry(c.viewportW, c.viewportH)
	return geom.RectFromCenterSize(c.position.Add(offset), half.Mul(2)), true
}

// Center returns the world-space center of the visible rectangle.
func (c Camera) Center() (geom.Vector2, bool) {
	rect, ok := c.VisibleRect()
	if !ok {
		return geom.Vector2{}, false
	}
	return rect.Center(), true
}

// ViewMatrix returns an affine transform from world coordinates to viewport
// coordinates without pixel rounding. It reports false until the camera has
// been framed.
func (c Camera) ViewMatrix() (geom.Transformation2D, bool) {
	if !c.framed {
		return geom.Transformation2D{}, false
	}

	t := geom.NewTransformation2D(
		geom.Vector2{},
		-c.rotation,
		geom.Vector2{X: c.zoom, Y: c.zoom},
	)

	anchor := anchorOffset(c.Anchor, c.viewportW, c.viewportH)
	t = t.Translate(anchor.Sub(t.MapPoint(c.position)))
	return t, true
}

// Position returns the framing's world-space position after interpolation and
// bounds clamping.
func (c Camera) Position() (geom.Vector2, bool) {
	if !c.framed {
		return geom.Vector2{}, false
	}
	return c.position, true
}

// Zoom returns the framing's zoom.
func (c Camera) Zoom() (float64, bool) {
	if !c.framed {
		return 0, false
	}
	return c.zoom, true
}

// Rotation returns the framing's rotation in radians.
func (c Camera) Rotation() (float64, bool) {
	if !c.framed {
		return 0, false
	}
	return c.rotation, true
}

// Validate returns an error if either anchor coordinate is NaN or outside
// [-0.5, 0.5], or FollowEase is nonempty and not a registered geom ease.
func (c Camera) Validate() error {
	if math.IsNaN(c.Anchor.X) || c.Anchor.X < -0.5 || c.Anchor.X > 0.5 {
		return fmt.Errorf("castrum: render: Camera.Validate: anchor X must be between -0.5 and 0.5, got %v", c.Anchor.X)
	}
	if math.IsNaN(c.Anchor.Y) || c.Anchor.Y < -0.5 || c.Anchor.Y > 0.5 {
		return fmt.Errorf("castrum: render: Camera.Validate: anchor Y must be between -0.5 and 0.5, got %v", c.Anchor.Y)
	}
	if c.FollowEase != "" {
		if _, ok := geom.EaseByName(c.FollowEase); !ok {
			return fmt.Errorf("castrum: render: Camera.Validate: camera follow ease %q is not a registered geom ease", c.FollowEase)
		}
	}
	return nil
}

// Translate returns the position reached by moving transform by a
// world-space displacement, without modifying transform.
//
// It constrains both the starting position and the destination to the camera
// bounds, accounting for the logical viewport dimensions in pixels, zoom,
// rotation, and anchor. A zero displacement only constrains the position. If
// the view cannot fit on an axis, its center is pinned to the bounds center
// on that axis.
//
// Translate returns an error for a nonpositive viewport size, invalid camera
// or zoom, non-finite position, displacement, or rotation, or a non-finite
// result. Scale components of zero mean 1; the resulting scale must be
// positive, finite, and uniform.
func (c Camera) Translate(transform core.Transform, displacement geom.Vector2, width, height int) (geom.Vector2, error) {
	if width <= 0 || height <= 0 {
		return geom.Vector2{}, fmt.Errorf("castrum: render: Camera.Translate: camera movement: logical viewport must be positive, got %dx%d", width, height)
	}
	if err := c.Validate(); err != nil {
		return geom.Vector2{}, err
	}
	for _, value := range []struct {
		name  string
		value float64
	}{
		{"position X", transform.Position.X},
		{"position Y", transform.Position.Y},
		{"displacement X", displacement.X},
		{"displacement Y", displacement.Y},
		{"rotation", transform.Rotation},
	} {
		if math.IsNaN(value.value) || math.IsInf(value.value, 0) {
			return geom.Vector2{}, fmt.Errorf("castrum: render: Camera.Translate: camera movement: %s must be finite, got %v", value.name, value.value)
		}
	}
	zoom, err := cameraZoom(transform.Scale, transform.Scale, 1)
	if err != nil {
		return geom.Vector2{}, err
	}
	view := Camera{
		Anchor:   c.Anchor,
		position: transform.Position,
		zoom:     zoom,
		rotation: transform.Rotation,
	}
	if !c.Bounds.IsEmpty() {
		view.clampToBounds(c.Bounds, width, height)
	}
	view.position = view.position.Add(displacement)
	if !c.Bounds.IsEmpty() {
		view.clampToBounds(c.Bounds, width, height)
	}
	if math.IsNaN(view.position.X) || math.IsInf(view.position.X, 0) ||
		math.IsNaN(view.position.Y) || math.IsInf(view.position.Y, 0) {
		return geom.Vector2{}, fmt.Errorf("castrum: render: Camera.Translate: camera movement: resulting position must be finite, got %v", view.position)
	}
	return view.position, nil
}

// The circumscribed extents keep culling and bounds checks conservative for
// rotated views.
func (c Camera) viewGeometry(width, height int) (offset, half geom.Vector2) {
	viewW := float64(width) / c.zoom
	viewH := float64(height) / c.zoom
	// The position maps to the anchor point; the view center sits
	// anchor-sized units away from it, on the opposite side.
	offset = geom.Vector2{
		X: -c.Anchor.X * viewW,
		Y: -c.Anchor.Y * viewH,
	}.Rotate(c.rotation)
	half = geom.Vector2{X: viewW / 2, Y: viewH / 2}
	if c.rotation != 0 {
		s, co := math.Abs(math.Sin(c.rotation)), math.Abs(math.Cos(c.rotation))
		half = geom.Vector2{X: co*half.X + s*half.Y, Y: s*half.X + co*half.Y}
	}
	return offset, half
}

func (c *Camera) clampToBounds(bounds geom.Rect, width, height int) {
	offset, half := c.viewGeometry(width, height)
	center := c.position.Add(offset)
	pinned := bounds.Center()
	center.X = clampAxis(center.X, bounds.Min.X+half.X, bounds.Max.X-half.X, pinned.X)
	center.Y = clampAxis(center.Y, bounds.Min.Y+half.Y, bounds.Max.Y-half.Y, pinned.Y)
	c.position = center.Sub(offset)
}

// engineCamera lets the collector prefer user cameras over the default camera.
type engineCamera struct{}

// SpawnEngineCamera creates the engine's default primary camera at the world
// origin with zoom 1. [Collector] uses it when no user-spawned primary camera
// is available.
func SpawnEngineCamera(w *core.World) (core.Entity, error) {
	return w.NewEntity(
		Camera{Primary: true},
		core.Transform{Position: geom.Vector2{}, Scale: geom.Vector2{X: 1, Y: 1}},
		engineCamera{},
	)
}

// PrimaryCamera returns the world's primary camera entity, preferring user
// cameras over the engine's default camera. Among equally preferred cameras,
// the first in query order wins. It reports false if no eligible primary
// camera is available. Eligible cameras must have [core.Transform] and
// [core.PrevTransform] components.
func PrimaryCamera(w *core.World) (core.Entity, bool) {
	user, engine := primaryCameraQueries(w)
	entity, _, _, _, ok := firstPrimary(user, engine)
	return entity, ok
}

func primaryCameraQueries(w *core.World) (*core.Query3[Camera, core.WorldTransform, core.PrevTransform], *core.Query4[Camera, core.WorldTransform, core.PrevTransform, engineCamera]) {
	primary := func(cam *Camera) bool { return cam.Primary }
	return core.NewQuery3[Camera, core.WorldTransform, core.PrevTransform](w).
			Exclude[engineCamera]().
			Where(func(_ core.Entity, cam *Camera, _ *core.WorldTransform, _ *core.PrevTransform) bool {
				return primary(cam)
			}),
		core.NewQuery4[Camera, core.WorldTransform, core.PrevTransform, engineCamera](w).
			Where(func(_ core.Entity, cam *Camera, _ *core.WorldTransform, _ *core.PrevTransform, _ *engineCamera) bool {
				return primary(cam)
			})
}

func firstPrimary(user *core.Query3[Camera, core.WorldTransform, core.PrevTransform], engine *core.Query4[Camera, core.WorldTransform, core.PrevTransform, engineCamera]) (core.Entity, Camera, core.WorldTransform, core.PrevTransform, bool) {
	if e, cam, tr, prev, ok := user.First(); ok {
		return e, cam, tr, prev, true
	}
	if e, cam, tr, prev, _, ok := engine.First(); ok {
		return e, cam, tr, prev, true
	}
	return core.Entity{}, Camera{}, core.WorldTransform{}, core.PrevTransform{}, false
}

func anchorOffset(anchor geom.Vector2, width, height int) geom.Vector2 {
	return geom.Vector2{
		X: (anchor.X + 0.5) * float64(width),
		Y: (anchor.Y + 0.5) * float64(height),
	}
}

func cameraZoom(prev, curr geom.Vector2, alpha float64) (float64, error) {
	if prev.X == 0 {
		prev.X = 1
	}
	if prev.Y == 0 {
		prev.Y = 1
	}
	if curr.X == 0 {
		curr.X = 1
	}
	if curr.Y == 0 {
		curr.Y = 1
	}
	for _, s := range []struct {
		when  string
		scale geom.Vector2
	}{
		{"previous", prev},
		{"current", curr},
	} {
		if math.IsInf(s.scale.X, 0) || math.IsInf(s.scale.Y, 0) ||
			math.IsNaN(s.scale.X) || math.IsNaN(s.scale.Y) {
			return 0, fmt.Errorf("castrum: render: cameraZoom: camera zoom (Transform.Scale) must be finite, %s scale %v", s.when, s.scale)
		}
		if s.scale.X <= 0 || s.scale.Y <= 0 {
			return 0, fmt.Errorf("castrum: render: cameraZoom: camera zoom (Transform.Scale) must be positive, %s scale %v", s.when, s.scale)
		}
		if s.scale.X != s.scale.Y {
			return 0, fmt.Errorf("castrum: render: cameraZoom: camera zoom (Transform.Scale) must be uniform, %s scale %v", s.when, s.scale)
		}
	}
	return prev.Lerp(curr, alpha).X, nil
}

func resolveFraming(cam Camera, prev core.PrevTransform, curr core.WorldTransform, alpha float64, width, height int) (Camera, error) {
	position, rotation, scale := geom.Transformation2D(curr).FromMatrix()
	zoom, err := cameraZoom(prev.Scale, scale, alpha)
	if err != nil {
		return Camera{}, err
	}
	cam.fold(
		prev.Position.Lerp(position, alpha),
		zoom,
		prev.Rotation+(rotation-prev.Rotation)*alpha,
		width, height,
	)
	if !cam.Bounds.IsEmpty() {
		cam.clampToBounds(cam.Bounds, width, height)
	}
	return cam, nil
}

func clampAxis(v, min, max, pin float64) float64 {
	if min > max {
		return pin
	}
	return math.Max(min, math.Min(max, v))
}
