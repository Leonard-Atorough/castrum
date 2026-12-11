package collision

import (
	"math"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

const floatTolerance = 1e-9

func mustTransformShape(t *testing.T, local shape, offset geom.Vector2, transform core.Transform) worldShape {
	t.Helper()
	got, ok := transformShape(local, offset, core.WorldTransform(transform.Matrix()))
	if !ok {
		t.Fatal("transformShape rejected a valid test shape")
	}
	return got
}

func assertNear(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > floatTolerance {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func assertVectorNear(t *testing.T, name string, got, want geom.Vector2) {
	t.Helper()
	if got.Distance(want) > floatTolerance {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestTransformShape_RectRotationBuildsConservativeBounds(t *testing.T) {
	shape := rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}})

	tests := []struct {
		name       string
		rotation   float64
		wantWidth  float64
		wantHeight float64
	}{
		{name: "90 degrees", rotation: math.Pi / 2, wantWidth: 2, wantHeight: 4},
		{name: "45 degrees", rotation: math.Pi / 4, wantWidth: 3 * math.Sqrt2, wantHeight: 3 * math.Sqrt2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := mustTransformShape(t, shape, geom.Vector2{}, core.Transform{Rotation: test.rotation}).bounds()
			assertNear(t, "bounds width", got.Width(), test.wantWidth)
			assertNear(t, "bounds height", got.Height(), test.wantHeight)
		})
	}
}

func TestTransformShape_PreservesLocalOffsetThroughRotation(t *testing.T) {
	shape := circleShape(geom.Circle{Center: geom.Vector2{X: 2, Y: 0}, Radius: 1})
	transformed := mustTransformShape(t, shape, geom.Vector2{}, core.Transform{
		Position: geom.Vector2{X: 10, Y: 5},
		Rotation: math.Pi / 2,
	})

	if transformed.kind != ShapeCircle {
		t.Fatalf("transformed kind = %v, want circle", transformed.kind)
	}
	assertVectorNear(t, "transformed circle center", transformed.transformation.T, geom.Vector2{X: 10, Y: 7})
}

func TestTransformShape_AppliesColliderOffsetBeforeRotation(t *testing.T) {
	transformed := mustTransformShape(t, circleShape(geom.Circle{Radius: 1}), geom.Vector2{X: 3, Y: 0}, core.Transform{
		Position: geom.Vector2{X: 1, Y: 1},
		Rotation: math.Pi / 2,
	})

	if transformed.kind != ShapeCircle {
		t.Fatalf("transformed kind = %v, want circle", transformed.kind)
	}
	assertVectorNear(t, "offset circle center", transformed.transformation.T, geom.Vector2{X: 1, Y: 4})
	wantBounds := geom.RectFromCenterSize(geom.Vector2{X: 1, Y: 4}, geom.Vector2{X: 2, Y: 2})
	gotBounds := transformed.bounds()
	assertVectorNear(t, "offset circle bounds min", gotBounds.Min, wantBounds.Min)
	assertVectorNear(t, "offset circle bounds max", gotBounds.Max, wantBounds.Max)
}

func TestTransformShape_CircleIgnoresScale(t *testing.T) {
	transformed := mustTransformShape(t, circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{
		Scale: geom.Vector2{X: 2, Y: 3},
	})

	if transformed.kind != ShapeCircle {
		t.Fatalf("transformed kind = %v, want circle", transformed.kind)
	}
	assertNear(t, "transformed circle radius", transformed.radius, 2)
	assertNear(t, "transformed bounds width", transformed.bounds().Width(), 4)
}

func TestTransformShape_RejectsUnknownKind(t *testing.T) {
	if _, ok := transformShape(shape{kind: ShapeKind(255)}, geom.Vector2{}, core.WorldTransform{}); ok {
		t.Fatal("transformShape accepted an unknown shape kind")
	}
}

func TestSegmentCircleHit(t *testing.T) {
	tests := []struct {
		name       string
		segment    geom.Segment
		circle     geom.Circle
		wantHit    bool
		wantT      float64
		wantPoint  geom.Vector2
		wantNormal geom.Vector2
	}{
		{
			name:       "first boundary hit",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{X: 2}},
			circle:     geom.Circle{Radius: 1},
			wantHit:    true,
			wantT:      0.25,
			wantPoint:  geom.Vector2{X: -1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:       "tangent",
			segment:    geom.Segment{Start: geom.Vector2{X: -2, Y: 1}, End: geom.Vector2{X: 2, Y: 1}},
			circle:     geom.Circle{Radius: 1},
			wantHit:    true,
			wantT:      0.5,
			wantPoint:  geom.Vector2{Y: 1},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:       "starts inside",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{X: 2}},
			circle:     geom.Circle{Radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:       "starts on boundary moving outward",
			segment:    geom.Segment{Start: geom.Vector2{X: 1}, End: geom.Vector2{X: 2}},
			circle:     geom.Circle{Radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{X: 1},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:    "miss",
			segment: geom.Segment{Start: geom.Vector2{X: -2, Y: 2}, End: geom.Vector2{X: 2, Y: 2}},
			circle:  geom.Circle{Radius: 1},
		},
		{
			name:       "zero length inside",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{}},
			circle:     geom.Circle{Radius: 1},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{X: 1},
		},
		{
			name:    "zero length outside",
			segment: geom.Segment{Start: geom.Vector2{X: 2}, End: geom.Vector2{X: 2}},
			circle:  geom.Circle{Radius: 1},
		},
		{
			name:       "long ray hits leading surface",
			segment:    geom.Segment{End: geom.Vector2{X: 2e9}},
			circle:     geom.Circle{Center: geom.Vector2{X: 1e9}, Radius: 1},
			wantHit:    true,
			wantT:      (1e9 - 1) / 2e9,
			wantPoint:  geom.Vector2{X: 1e9 - 1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:    "long ray misses nearby circle",
			segment: geom.Segment{Start: geom.Vector2{Y: 2}, End: geom.Vector2{X: 2e9, Y: 2}},
			circle:  geom.Circle{Center: geom.Vector2{X: 1e9}, Radius: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			circle := mustTransformShape(t, circleShape(test.circle), geom.Vector2{}, core.Transform{})
			got := segmentCircleHit(test.segment, circle)
			if got.hit != test.wantHit {
				t.Fatalf("hit = %v, want %v", got.hit, test.wantHit)
			}
			if !got.hit {
				return
			}
			assertNear(t, "t", got.t, test.wantT)
			assertVectorNear(t, "point", got.point, test.wantPoint)
			assertVectorNear(t, "normal", got.normal, test.wantNormal)
		})
	}
}

func TestSegmentRectHit(t *testing.T) {
	tests := []struct {
		name       string
		segment    geom.Segment
		rect       geom.Rect
		transform  core.Transform
		wantHit    bool
		wantT      float64
		wantPoint  geom.Vector2
		wantNormal geom.Vector2
	}{
		{
			name:       "enters from left",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{X: 2}},
			rect:       geom.Rect{Min: geom.Vector2{X: -1, Y: -1}, Max: geom.Vector2{X: 1, Y: 1}},
			wantHit:    true,
			wantT:      0.25,
			wantPoint:  geom.Vector2{X: -1},
			wantNormal: geom.Vector2{X: -1},
		},
		{
			name:       "starts inside nearest face",
			segment:    geom.Segment{Start: geom.Vector2{}, End: geom.Vector2{Y: 2}},
			rect:       geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:    "parallel outside slab",
			segment: geom.Segment{Start: geom.Vector2{X: 2, Y: -2}, End: geom.Vector2{X: 2, Y: 2}},
			rect:    geom.Rect{Min: geom.Vector2{X: -1, Y: -1}, Max: geom.Vector2{X: 1, Y: 1}},
		},
		{
			name:       "zero length inside",
			segment:    geom.Segment{},
			rect:       geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}},
			wantHit:    true,
			wantPoint:  geom.Vector2{},
			wantNormal: geom.Vector2{Y: 1},
		},
		{
			name:       "corner touch",
			segment:    geom.Segment{Start: geom.Vector2{X: -2}, End: geom.Vector2{Y: 2}},
			rect:       geom.Rect{Min: geom.Vector2{X: -1, Y: -1}, Max: geom.Vector2{X: 1, Y: 1}},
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
			rect:       geom.Rect{Min: geom.Vector2{X: -2, Y: -1}, Max: geom.Vector2{X: 2, Y: 1}},
			transform:  core.Transform{Rotation: math.Pi / 2},
			wantHit:    true,
			wantT:      1.0 / 6,
			wantPoint:  geom.Vector2{Y: -2},
			wantNormal: geom.Vector2{Y: -1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rect := mustTransformShape(t, rectangleShape(test.rect), geom.Vector2{}, test.transform)
			got := segmentShapeHit(test.segment, rect)
			if got.hit != test.wantHit {
				t.Fatalf("hit = %v, want %v", got.hit, test.wantHit)
			}
			if !got.hit {
				return
			}
			assertNear(t, "t", got.t, test.wantT)
			assertVectorNear(t, "point", got.point, test.wantPoint)
			assertVectorNear(t, "normal", got.normal, test.wantNormal)
		})
	}
}

func TestContactBetween_RotatedRectanglesUseOrientedGeometry(t *testing.T) {
	shape := rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -0.5}, Max: geom.Vector2{X: 2, Y: 0.5}})
	verticalA := mustTransformShape(t, shape, geom.Vector2{}, core.Transform{Rotation: math.Pi / 2})
	verticalB := mustTransformShape(t, shape, geom.Vector2{}, core.Transform{
		Position: geom.Vector2{Y: 3.5},
		Rotation: math.Pi / 2,
	})

	hit := contactBetween(verticalA, verticalB)
	if !hit.collided {
		t.Fatal("expected vertically aligned rotated rectangles to collide")
	}
	assertNear(t, "penetration", hit.penetration, 0.5)
	assertVectorNear(t, "normal", hit.normal, geom.Vector2{Y: 1})
}

func TestContactBetween_CircleCircleNormalPointsFirstToSecond(t *testing.T) {
	a := mustTransformShape(t, circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{})
	b := mustTransformShape(t, circleShape(geom.Circle{Radius: 2}), geom.Vector2{}, core.Transform{Position: geom.Vector2{X: 3}})

	hit := contactBetween(a, b)
	if !hit.collided {
		t.Fatal("overlapping circles should collide")
	}
	assertNear(t, "penetration", hit.penetration, 1)
	assertVectorNear(t, "normal", hit.normal, geom.Vector2{X: 1})
	assertVectorNear(t, "point", hit.point, geom.Vector2{X: 2})

	// The same pair in the other order mirrors the normal.
	flipped := contactBetween(b, a)
	if !flipped.collided {
		t.Fatal("overlapping circles should collide in either order")
	}
	assertNear(t, "reversed penetration", flipped.penetration, hit.penetration)
	assertVectorNear(t, "reversed normal", flipped.normal, geom.Vector2{X: -1})
	assertVectorNear(t, "reversed point", flipped.point, geom.Vector2{X: 1})
}

func TestContactBetween_CircleRectNormalPointsFirstToSecond(t *testing.T) {
	circle := mustTransformShape(t, circleShape(geom.Circle{Center: geom.Vector2{X: 5}, Radius: 1}), geom.Vector2{}, core.Transform{})
	rect := mustTransformShape(t, rectangleShape(geom.Rect{Min: geom.Vector2{X: 2, Y: -1}, Max: geom.Vector2{X: 4, Y: 1}}), geom.Vector2{}, core.Transform{})

	// The circle touches the rect's edge: distance from (5,0) to the
	// rect equals the radius, and touching counts.
	hit := contactBetween(circle, rect)
	if !hit.collided {
		t.Fatal("circle touching the rect edge should collide")
	}
	assertNear(t, "touching penetration", hit.penetration, 0)
	assertVectorNear(t, "normal", hit.normal, geom.Vector2{X: -1})
	assertVectorNear(t, "point", hit.point, geom.Vector2{X: 4})

	// The rect-first order mirrors the same pair's normal.
	flipped := contactBetween(rect, circle)
	if !flipped.collided {
		t.Fatal("touching circle and rect should collide in either order")
	}
	assertNear(t, "reversed penetration", flipped.penetration, hit.penetration)
	assertVectorNear(t, "reversed normal", flipped.normal, geom.Vector2{X: 1})
	assertVectorNear(t, "reversed point", flipped.point, hit.point)
}

// A circle contained in a rect reports the full depth to separate -
// boundary distance plus the radius - with separation toward the nearest face.
func TestContactBetween_ContainedCircleDepth(t *testing.T) {
	rect := mustTransformShape(t,
		rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}}),
		geom.Vector2{}, core.Transform{},
	)
	tests := []struct {
		name      string
		circle    geom.Circle
		wantDepth float64
		wantPoint geom.Vector2
	}{
		{
			name:      "inside",
			circle:    geom.Circle{Center: geom.Vector2{X: 1}, Radius: 0.5},
			wantDepth: 1.5,
			wantPoint: geom.Vector2{X: 2},
		},
		{
			name:      "center on boundary",
			circle:    geom.Circle{Center: geom.Vector2{X: 2}, Radius: 0.5},
			wantDepth: 0.5,
			wantPoint: geom.Vector2{X: 2},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			circle := mustTransformShape(t, circleShape(test.circle), geom.Vector2{}, core.Transform{})
			hit := contactBetween(circle, rect)
			if !hit.collided {
				t.Fatal("contained circle should collide")
			}
			assertNear(t, "penetration", hit.penetration, test.wantDepth)
			assertVectorNear(t, "normal", hit.normal, geom.Vector2{X: -1})
			assertVectorNear(t, "point", hit.point, test.wantPoint)
		})
	}
}

func TestContactBetween_CircleBoxFaceInvariants(t *testing.T) {
	rotations := []struct {
		name  string
		angle float64
	}{
		{name: "0deg"},
		{name: "45deg", angle: math.Pi / 4},
	}
	faces := []struct {
		name      string
		direction geom.Vector2
	}{
		{name: "right", direction: geom.Vector2{X: 1}},
		{name: "left", direction: geom.Vector2{X: -1}},
		{name: "top", direction: geom.Vector2{Y: 1}},
		{name: "bottom", direction: geom.Vector2{Y: -1}},
	}
	offsets := []struct {
		name  string
		value float64
	}{
		{name: "outside", value: 0.01},
		{name: "touching"},
		{name: "inside", value: -0.01},
	}
	for _, rotation := range rotations {
		for _, face := range faces {
			for _, offset := range offsets {
				t.Run(rotation.name+"/"+face.name+"/"+offset.name, func(t *testing.T) {
					rect := mustTransformShape(t,
						rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}}),
						geom.Vector2{}, core.Transform{Rotation: rotation.angle},
					)
					outward := face.direction.Rotate(rotation.angle)
					circle := mustTransformShape(t,
						circleShape(geom.Circle{Center: outward.Mul(2 + offset.value), Radius: 0.5}),
						geom.Vector2{}, core.Transform{},
					)
					hit := contactBetween(circle, rect)
					if !hit.collided {
						t.Fatal("overlapping circle and box should collide")
					}
					assertVectorNear(t, "normal", hit.normal, outward.Mul(-1))
					assertNear(t, "normal length", hit.normal.Length(), 1)
					assertVectorNear(t, "point", hit.point, outward.Mul(2))
					assertNear(t, "penetration", hit.penetration, 0.5-offset.value)

					reversed := contactBetween(rect, circle)
					if !reversed.collided {
						t.Fatal("overlapping circle and box should collide in either order")
					}
					if reversed.normal.Distance(hit.normal.Mul(-1)) > floatTolerance ||
						reversed.point.Distance(hit.point) > floatTolerance ||
						math.Abs(reversed.penetration-hit.penetration) > floatTolerance {
						t.Errorf("reversed contact = %+v, want mirrored %+v", reversed, hit)
					}

					movedCircle := circle
					movedCircle.transformation.T = circle.transformation.T.Sub(hit.normal.Mul(hit.penetration))
					if remaining := contactBetween(movedCircle, rect); remaining.collided && remaining.penetration > 1e-9 {
						t.Errorf("negative normal * penetration did not separate circle: %+v", remaining)
					}
					movedRect := rect
					movedRect.transformation.T = rect.transformation.T.Sub(reversed.normal.Mul(reversed.penetration))
					if remaining := contactBetween(movedRect, circle); remaining.collided && remaining.penetration > 1e-9 {
						t.Errorf("negative normal * penetration did not separate box: %+v", remaining)
					}
				})
			}
		}
	}

	// Equal face depths deterministically choose the positive local X face.
	rect := mustTransformShape(t,
		rectangleShape(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}}),
		geom.Vector2{}, core.Transform{},
	)
	circle := mustTransformShape(t, circleShape(geom.Circle{Radius: 0.5}), geom.Vector2{}, core.Transform{})
	hit := contactBetween(circle, rect)
	if !hit.collided {
		t.Fatal("circle inside a box should collide")
	}
	assertVectorNear(t, "tied-face normal", hit.normal, geom.Vector2{X: -1})
	assertVectorNear(t, "tied-face point", hit.point, geom.Vector2{X: 2})
	assertNear(t, "tied-face penetration", hit.penetration, 2.5)
}
