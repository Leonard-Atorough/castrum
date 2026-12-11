package collision

import (
	"fmt"
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

func TestTransformShape_RectRotationBuildsConservativeBounds(t *testing.T) {
	shape := rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}})

	rotated90 := transformShape(shape, geom.Vector2{}, core.Transform{Rotation: math.Pi / 2})
	if got := rotated90.bounds.Width(); math.Abs(got-2) > 1e-9 {
		t.Errorf("90-degree bounds width = %v, want 2", got)
	}
	if got := rotated90.bounds.Height(); math.Abs(got-4) > 1e-9 {
		t.Errorf("90-degree bounds height = %v, want 4", got)
	}

	rotated45 := transformShape(shape, geom.Vector2{}, core.Transform{Rotation: math.Pi / 4})
	wantExtent := 3 * math.Sqrt(2)
	if got := rotated45.bounds.Width(); math.Abs(got-wantExtent) > 1e-9 {
		t.Errorf("45-degree bounds width = %v, want %v", got, wantExtent)
	}
	if got := rotated45.bounds.Height(); math.Abs(got-wantExtent) > 1e-9 {
		t.Errorf("45-degree bounds height = %v, want %v", got, wantExtent)
	}
}

func TestTransformShape_PreservesLocalOffsetThroughRotation(t *testing.T) {
	shape := circleShape(geom.Circle{Center: geom.Vector2{X: 2, Y: 0}, Radius: 1})
	transformed := transformShape(shape, geom.Vector2{}, core.Transform{
		Position: geom.Vector2{X: 10, Y: 5},
		Rotation: math.Pi / 2,
	})

	circle, ok := transformed.shape.(worldCircle)
	if !ok {
		t.Fatalf("transformed shape type = %T, want worldCircle", transformed.shape)
	}
	if math.Abs(circle.center.X-10) > 1e-9 || math.Abs(circle.center.Y-7) > 1e-9 {
		t.Errorf("transformed circle center = %v, want (10, 7)", circle.center)
	}
}

func TestTransformShape_AppliesColliderOffsetBeforeRotation(t *testing.T) {
	transformed := transformShape(circleShape(geom.Circle{Radius: 1}), geom.Vector2{X: 3, Y: 0}, core.Transform{
		Position: geom.Vector2{X: 1, Y: 1},
		Rotation: math.Pi / 2,
	})

	circle, ok := transformed.shape.(worldCircle)
	if !ok {
		t.Fatalf("transformed shape type = %T, want worldCircle", transformed.shape)
	}
	if math.Abs(circle.center.X-1) > 1e-9 || math.Abs(circle.center.Y-4) > 1e-9 {
		t.Errorf("offset circle center = %v, want (1, 4)", circle.center)
	}
	wantBounds := geom.RectFromCenterSize(geom.Vector2{X: 1, Y: 4}, geom.Vector2{X: 2, Y: 2})
	if transformed.bounds.Min.Distance(wantBounds.Min) > 1e-9 ||
		transformed.bounds.Max.Distance(wantBounds.Max) > 1e-9 {
		t.Errorf("offset circle bounds = %v, want %v", transformed.bounds, wantBounds)
	}
}

func TestTransformShape_CircleIgnoresScale(t *testing.T) {
	transformed := transformShape(circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{
		Scale: geom.Vector2{X: 2, Y: 3},
	})

	circle, ok := transformed.shape.(worldCircle)
	if !ok {
		t.Fatalf("transformed shape type = %T, want worldCircle", transformed.shape)
	}
	if circle.radius != 2 {
		t.Errorf("transformed circle radius = %v, want 2 (scale must not affect colliders)", circle.radius)
	}
	if got := transformed.bounds.Width(); math.Abs(got-4) > 1e-9 {
		t.Errorf("transformed bounds width = %v, want 4 (bounds follow the shape, not the scale)", got)
	}
}

func TestSegmentCircleHit(t *testing.T) {
	tests := []struct {
		name       string
		segment    geom.Segment
		circle     worldCircle
		wantHit    bool
		wantT      float64
		wantPoint  geom.Vector2
		wantNormal geom.Vector2
	}{
		{
			name:       "first boundary hit",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{X: 2}},
			circle:     worldCircle{radius: 1},
			wantHit:    true,
			wantT:      0.25,
			wantPoint:  geom.Vector2{X: -1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:       "tangent",
			segment:    geom.Segment{Start: geom.Vector2{X: -2, Y: 1}, End: geom.Vector2{X: 2, Y: 1}},
			circle:     worldCircle{radius: 1},
			wantHit:    true,
			wantT:      0.5,
			wantPoint:  geom.Vector2{Y: 1},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:       "starts inside",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{X: 2}},
			circle:     worldCircle{radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:       "starts on boundary moving outward",
			segment:    geom.Segment{Start: geom.Vector2{X: 1}, End: geom.Vector2{X: 2}},
			circle:     worldCircle{radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{X: 1},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:    "miss",
			segment: geom.Segment{Start: geom.Vector2{X: -2, Y: 2}, End: geom.Vector2{X: 2, Y: 2}},
			circle:  worldCircle{radius: 1},
		},
		{
			name:       "zero length inside",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{}},
			circle:     worldCircle{radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:    "zero length outside",
			segment: geom.Segment{Start: geom.Vector2{X: 2}, End: geom.Vector2{X: 2}},
			circle:  worldCircle{radius: 1},
		},
		{
			name:       "long ray hits leading surface",
			segment:    geom.Segment{End: geom.Vector2{X: 2e9}},
			circle:     worldCircle{center: geom.Vector2{X: 1e9}, radius: 1},
			wantHit:    true,
			wantT:      (1e9 - 1) / 2e9,
			wantPoint:  geom.Vector2{X: 1e9 - 1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:    "long ray misses nearby circle",
			segment: geom.Segment{Start: geom.Vector2{Y: 2}, End: geom.Vector2{X: 2e9, Y: 2}},
			circle:  worldCircle{center: geom.Vector2{X: 1e9}, radius: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := segmentCircleHit(test.segment, test.circle)
			if got.hit != test.wantHit {
				t.Fatalf("hit = %v, want %v", got.hit, test.wantHit)
			}
			if !got.hit {
				return
			}
			if math.Abs(got.t-test.wantT) > 1e-9 {
				t.Errorf("t = %v, want %v", got.t, test.wantT)
			}
			if got.point != test.wantPoint {
				t.Errorf("point = %v, want %v", got.point, test.wantPoint)
			}
			if got.normal != test.wantNormal {
				t.Errorf("normal = %v, want %v", got.normal, test.wantNormal)
			}
		})
	}
}

func TestSegmentRectHit(t *testing.T) {
	tests := []struct {
		name       string
		segment    geom.Segment
		rect       orientedRect
		wantHit    bool
		wantT      float64
		wantPoint  geom.Vector2
		wantNormal geom.Vector2
	}{
		{
			name:       "enters from left",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{X: 2}},
			rect:       orientedRect{halfExtents: geom.Vector2{X: 1, Y: 1}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}},
			wantHit:    true,
			wantT:      0.25,
			wantPoint:  geom.Vector2{X: -1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:       "starts inside nearest face",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{Y: 2}},
			rect:       orientedRect{halfExtents: geom.Vector2{X: 2, Y: 1}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:    "parallel outside slab",
			segment: geom.Segment{Start: geom.Vector2{X: 2, Y: -2}, End: geom.Vector2{X: 2, Y: 2}},
			rect:    orientedRect{halfExtents: geom.Vector2{X: 1, Y: 1}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}},
		},
		{
			name:       "zero length inside",
			segment:    geom.Segment{},
			rect:       orientedRect{halfExtents: geom.Vector2{X: 2, Y: 1}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:       "corner touch",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{Y: 2}},
			rect:       orientedRect{halfExtents: geom.Vector2{X: 1, Y: 1}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}},
			wantHit:    true,
			wantT:      0.5,
			wantPoint:  geom.Vector2{X: -1, Y: 1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name: "rotated rectangle",
			segment: geom.Segment{
				Start: geom.Vector2{Y: -3},
				End:   geom.Vector2{Y: 3},
			},
			rect: func() orientedRect {
				shape := transformShape(
					rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}}),
					geom.Vector2{},
					core.Transform{Rotation: math.Pi / 2},
				)
				return shape.shape.(orientedRect)
			}(),
			wantHit:    true,
			wantT:      1.0 / 6,
			wantPoint:  geom.Vector2{Y: -2},
			wantNormal: geom.Vector2{Y: -1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := segmentShapeHit(test.segment, test.rect)
			if got.hit != test.wantHit {
				t.Fatalf("hit = %v, want %v", got.hit, test.wantHit)
			}
			if !got.hit {
				return
			}
			if math.Abs(got.t-test.wantT) > 1e-9 {
				t.Errorf("t = %v, want %v", got.t, test.wantT)
			}
			if got.point.Distance(test.wantPoint) > 1e-9 {
				t.Errorf("point = %v, want %v", got.point, test.wantPoint)
			}
			if got.normal.Distance(test.wantNormal) > 1e-9 {
				t.Errorf("normal = %v, want %v", got.normal, test.wantNormal)
			}
		})
	}
}

func TestContactBetween_RotatedRectanglesUseOrientedGeometry(t *testing.T) {
	shape := rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -0.5}, Max: geom.Vector2{X: 2, Y: 0.5}})
	verticalA := transformShape(shape, geom.Vector2{}, core.Transform{Rotation: math.Pi / 2})
	verticalB := transformShape(shape, geom.Vector2{}, core.Transform{
		Position: geom.Vector2{Y: 3.5},
		Rotation: math.Pi / 2,
	})

	if !contactBetween(verticalA.shape, verticalB.shape).collided {
		t.Fatal("expected vertically aligned rotated rectangles to collide")
	}
}

func TestContactBetween_CircleCircleNormalPointsFirstToSecond(t *testing.T) {
	a := transformShape(circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{})
	b := transformShape(circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{Position: geom.Vector2{X: 3, Y: 0}})

	hit := contactBetween(a.shape, b.shape)
	if !hit.collided {
		t.Fatal("overlapping circles should collide")
	}
	if math.Abs(hit.penetration-1) > 1e-9 {
		t.Errorf("penetration = %v, want 1", hit.penetration)
	}
	if math.Abs(hit.normal.X-1) > 1e-9 || math.Abs(hit.normal.Y) > 1e-9 {
		t.Errorf("normal = %v, want (1, 0)", hit.normal)
	}

	// The same pair in the other order mirrors the normal.
	flipped := contactBetween(b.shape, a.shape)
	if math.Abs(flipped.normal.X+1) > 1e-9 || math.Abs(flipped.normal.Y) > 1e-9 {
		t.Errorf("flipped normal = %v, want (-1, 0)", flipped.normal)
	}
}

func TestContactBetween_CircleRectNormalPointsFirstToSecond(t *testing.T) {
	circle := transformShape(circleShape(geom.Circle{Center: geom.Vector2{X: 5, Y: 0}, Radius: 1}), geom.Vector2{}, core.Transform{})
	rect := transformShape(rectangleShape(geom.Rect{Min: geom.Vector2{X: 2, Y: -1}, Max: geom.Vector2{X: 4, Y: 1}}), geom.Vector2{}, core.Transform{})

	// The circle touches the rect's edge: distance from (5,0) to the
	// rect equals the radius, and touching counts.
	hit := contactBetween(circle.shape, rect.shape)
	if !hit.collided {
		t.Fatal("circle touching the rect edge should collide")
	}
	if math.Abs(hit.penetration) > 1e-9 {
		t.Errorf("touching penetration = %v, want 0", hit.penetration)
	}
	if math.Abs(hit.normal.X+1) > 1e-9 || math.Abs(hit.normal.Y) > 1e-9 {
		t.Errorf("normal = %v, want (-1, 0) pointing from the circle toward the rect", hit.normal)
	}
	if math.Abs(hit.point.X-4) > 1e-9 || math.Abs(hit.point.Y) > 1e-9 {
		t.Errorf("point = %v, want (4, 0)", hit.point)
	}

	// The rect-first order mirrors the same pair's normal.
	flipped := contactBetween(rect.shape, circle.shape)
	if math.Abs(flipped.normal.X-1) > 1e-9 || math.Abs(flipped.normal.Y) > 1e-9 {
		t.Errorf("flipped normal = %v, want (1, 0)", flipped.normal)
	}
}

// A circle contained in a rect reports the full depth to separate -
// boundary distance plus the radius - with separation toward the nearest face.
func TestContactBetween_ContainedCircleDepth(t *testing.T) {
	rect := transformShape(rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}}), geom.Vector2{}, core.Transform{})

	// Center one unit right of the rect's center: the nearest face is
	// the right wall, one unit away.
	contained := transformShape(circleShape(geom.Circle{Center: geom.Vector2{X: 1, Y: 0}, Radius: 0.5}), geom.Vector2{}, core.Transform{})
	hit := contactBetween(contained.shape, rect.shape)
	if !hit.collided {
		t.Fatal("contained circle should collide")
	}
	if math.Abs(hit.penetration-1.5) > 1e-9 {
		t.Errorf("penetration = %v, want 1.5 (boundary distance 1 plus radius 0.5)", hit.penetration)
	}
	if hit.normal != (geom.Vector2{X: -1, Y: 0}) {
		t.Errorf("normal = %v, want (-1, 0) opposite the nearest escape direction", hit.normal)
	}
	if hit.point != (geom.Vector2{X: 2, Y: 0}) {
		t.Errorf("point = %v, want (2, 0) on the nearest face", hit.point)
	}

	// A center exactly on the boundary is the depth-zero case of the
	// same rule: the penetration is the radius alone.
	onEdge := transformShape(circleShape(geom.Circle{Center: geom.Vector2{X: 2, Y: 0}, Radius: 0.5}), geom.Vector2{}, core.Transform{})
	hit = contactBetween(onEdge.shape, rect.shape)
	if !hit.collided {
		t.Fatal("circle centered on the rect's edge should collide")
	}
	if math.Abs(hit.penetration-0.5) > 1e-9 {
		t.Errorf("on-boundary penetration = %v, want 0.5 (the radius)", hit.penetration)
	}
}

func TestContactBetween_CircleBoxFaceInvariants(t *testing.T) {
	for _, rotation := range []float64{0, math.Pi / 4} {
		for _, face := range []geom.Vector2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			for _, offset := range []float64{0.01, 0, -0.01} {
				t.Run(fmt.Sprintf("rotation=%g/face=%v/offset=%g", rotation, face, offset), func(t *testing.T) {
					rect := transformShape(
						rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}}),
						geom.Vector2{}, core.Transform{Rotation: rotation},
					).shape.(orientedRect)
					outward := face.Rotate(rotation)
					circle := worldCircle{center: outward.Mul(2 + offset), radius: 0.5}
					hit := contactBetween(circle, rect)
					if !hit.collided {
						t.Fatal("overlapping circle and box should collide")
					}
					if hit.normal.Distance(outward.Mul(-1)) > 1e-9 || math.Abs(hit.normal.Length()-1) > 1e-9 {
						t.Errorf("normal = %v, want unit inward normal %v", hit.normal, outward.Mul(-1))
					}
					if hit.point.Distance(outward.Mul(2)) > 1e-9 || math.Abs(hit.penetration-(0.5-offset)) > 1e-9 {
						t.Errorf("point/depth = %v/%g, want nearest face %v/full escape %g", hit.point, hit.penetration, outward.Mul(2), 0.5-offset)
					}
					reversed := contactBetween(rect, circle)
					if !reversed.collided || reversed.normal.Distance(hit.normal.Mul(-1)) > 1e-9 ||
						reversed.point.Distance(hit.point) > 1e-9 || math.Abs(reversed.penetration-hit.penetration) > 1e-9 {
						t.Errorf("reversed contact = %+v, want mirrored %+v", reversed, hit)
					}
					movedCircle := circle
					movedCircle.center = circle.center.Sub(hit.normal.Mul(hit.penetration))
					if remaining := contactBetween(movedCircle, rect); remaining.collided && remaining.penetration > 1e-9 {
						t.Errorf("negative normal * penetration did not separate circle: %+v", remaining)
					}
					movedRect := rect
					movedRect.center = rect.center.Sub(reversed.normal.Mul(reversed.penetration))
					if remaining := contactBetween(movedRect, circle); remaining.collided && remaining.penetration > 1e-9 {
						t.Errorf("negative normal * penetration did not separate box: %+v", remaining)
					}
				})
			}
		}
	}
	// Equal face depths deterministically choose the positive local X face.
	rect := orientedRect{halfExtents: geom.Vector2{X: 2, Y: 2}, axes: [2]geom.Vector2{{X: 1}, {Y: 1}}}
	hit := contactBetween(worldCircle{radius: 0.5}, rect)
	if hit.normal != (geom.Vector2{X: -1}) || hit.point != (geom.Vector2{X: 2}) || hit.penetration != 2.5 {
		t.Fatalf("tied-face contact = %+v", hit)
	}
}
