package collision

import (
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

type worldShape struct {
	kind           ShapeKind
	transformation geom.Transformation2D
	halfExtents    geom.Vector2
	radius         float64
}

func (w worldShape) bounds() geom.Rect {
	if w.kind == ShapeCircle {
		return geom.RectFromCenterSize(w.transformation.T, geom.Vector2{X: w.radius * 2, Y: w.radius * 2})
	}
	sin, cos := math.Sincos(w.transformation.Rotation())
	ex := math.Abs(cos)*w.halfExtents.X + math.Abs(sin)*w.halfExtents.Y
	ey := math.Abs(sin)*w.halfExtents.X + math.Abs(cos)*w.halfExtents.Y
	return geom.RectFromCenterSize(w.transformation.T, geom.Vector2{X: ex * 2, Y: ey * 2})
}

func transformShape(shape shape, offset geom.Vector2, transform core.Transform) (worldShape, bool) {
	pose := geom.Identity().Translate(shape.center.Add(offset)).
		Concat(geom.NewTransformation2D(transform.Position, transform.Rotation, geom.Vector2{X: 1, Y: 1}))
	switch shape.kind {
	case ShapeRectangle:
		return worldShape{kind: ShapeRectangle, transformation: pose, halfExtents: shape.halfExtents}, true
	case ShapeCircle:
		return worldShape{kind: ShapeCircle, transformation: pose, radius: shape.radius}, true
	default:
		return worldShape{}, false
	}
}

type contact struct {
	collided    bool
	point       geom.Vector2
	normal      geom.Vector2
	penetration float64
}

func contactBetween(a, b worldShape) contact {
	switch {
	case a.kind == ShapeCircle && b.kind == ShapeCircle:
		return circleCircleContact(a, b)
	case a.kind == ShapeRectangle && b.kind == ShapeRectangle:
		return rectRectContact(a, b)
	case a.kind == ShapeCircle:
		return circleRectContact(a, b)
	default:
		hit := circleRectContact(b, a)
		hit.normal = hit.normal.Mul(-1)
		return hit
	}
}

func circleCircleContact(a, b worldShape) contact {
	delta := b.transformation.T.Sub(a.transformation.T)
	dist := delta.Length()
	minDist := a.radius + b.radius
	if dist > minDist {
		return contact{}
	}

	if dist == 0 {
		return contact{collided: true, penetration: minDist,
			normal: geom.Vector2{X: 1, Y: 0}, point: a.transformation.T,
		}
	}

	normal := delta.Div(dist)
	return contact{collided: true, penetration: minDist - dist,
		normal: normal,
		point:  a.transformation.T.Add(normal.Mul(a.radius)),
	}
}

func circleRectContact(circle, rect worldShape) contact {
	inv, _ := rect.transformation.Inverse()
	local := inv.MapPoint(circle.transformation.T)

	closestLocal := geom.Vector2{
		X: math.Max(-rect.halfExtents.X, math.Min(local.X, rect.halfExtents.X)),
		Y: math.Max(-rect.halfExtents.Y, math.Min(local.Y, rect.halfExtents.Y)),
	}

	if closestLocal == local {
		normal, depth := shallowestWall(local, rect.halfExtents)
		worldNormal := rect.transformation.A.Mul(normal.X).Add(rect.transformation.B.Mul(normal.Y))
		return contact{collided: true, penetration: depth + circle.radius,
			normal: worldNormal.Mul(-1),
			point:  rect.transformation.MapPoint(
				local.Add(normal.Mul(depth)),
			),
		}
	}

	closest := rect.transformation.MapPoint(closestLocal)
	delta := circle.transformation.T.Sub(closest)
	dist := delta.Length()
	if dist > circle.radius {
		return contact{}
	}

	normal := closest.Sub(circle.transformation.T).Div(dist)
	return contact{collided: true, penetration: circle.radius - dist,
		normal: normal, point: closest,
	}
}

func rectRectContact(a, b worldShape) contact {
	axes := [4]geom.Vector2{a.transformation.A, a.transformation.B, b.transformation.A, b.transformation.B}
	minimumOverlap := math.Inf(1)
	minimumAxis := geom.Vector2{}
	centerDelta := b.transformation.T.Sub(a.transformation.T)

	for _, axis := range axes {
		centerDistance := math.Abs(centerDelta.Dot(axis))
		radiusA := a.halfExtents.X*math.Abs(a.transformation.A.Dot(axis)) +
			a.halfExtents.Y*math.Abs(a.transformation.B.Dot(axis))
		radiusB := b.halfExtents.X*math.Abs(b.transformation.A.Dot(axis)) +
			b.halfExtents.Y*math.Abs(b.transformation.B.Dot(axis))

		if overlap := radiusA + radiusB - centerDistance; overlap < 0 {
			return contact{}
		} else if overlap < minimumOverlap {
			minimumOverlap = overlap
			minimumAxis = axis
		}
	}

	if centerDelta.Dot(minimumAxis) < 0 {
		minimumAxis = minimumAxis.Mul(-1)
	}
	point := a.transformation.T.
		Add(a.transformation.A.Mul(a.halfExtents.X * math.Copysign(1,
			minimumAxis.Dot(a.transformation.A)))).
		Add(a.transformation.B.Mul(a.halfExtents.Y * math.Copysign(1,
			minimumAxis.Dot(a.transformation.B))))
	return contact{collided: true, penetration: minimumOverlap,
		normal: minimumAxis, point: point,
	}
}

type segmentHit struct {
	hit    bool
	t      float64
	point  geom.Vector2
	normal geom.Vector2
}

func segmentShapeHit(segment geom.Segment, shape worldShape) segmentHit {
	switch shape.kind {
	case ShapeCircle:
		return segmentCircleHit(segment, shape)
	case ShapeRectangle:
		return segmentRectHit(segment, shape)
	}
	return segmentHit{}
}

func radialNormal(offset geom.Vector2) geom.Vector2 {
	if offset.X == 0 && offset.Y == 0 {
		return geom.Vector2{X: 1, Y: 0}
	}
	return offset.Normalize()
}

func segmentCircleHit(segment geom.Segment, circle worldShape) segmentHit {
	direction := segment.End.Sub(segment.Start)
	offset := segment.Start.Sub(circle.transformation.T)
	if offset.Length() <= circle.radius {
		return segmentHit{hit: true, point: segment.Start, normal: radialNormal(offset)}
	}
	length := direction.Length()
	if length == 0 {
		return segmentHit{}
	}
	unit := direction.Normalize()
	along := -offset.Dot(unit)
	perpendicular := offset.Cross(unit)
	if along < 0 || math.Abs(perpendicular) > circle.radius {
		return segmentHit{}
	}
	// Closest approach avoids subtracting nearly equal quadratic terms.
	ratio := math.Abs(perpendicular) / circle.radius
	halfChord := circle.radius * math.Sqrt((1-ratio)*(1+ratio))
	distance := along - halfChord
	if distance < 0 || distance > length {
		return segmentHit{}
	}
	point := segment.Start.Add(unit.Mul(distance))
	normal := geom.Vector2{X: unit.Y * perpendicular, Y: -unit.X * perpendicular}.
		Sub(unit.Mul(halfChord)).Normalize()
	return segmentHit{
		hit:    true,
		t:      distance / length,
		point:  point,
		normal: normal,
	}
}

func segmentRectHit(segment geom.Segment, rect worldShape) segmentHit {
	inv, _ := rect.transformation.Inverse() // rigid: det is 1 by construction
	localStart := inv.MapPoint(segment.Start)
	localEnd := inv.MapPoint(segment.End)

	origins := [2]float64{localStart.X, localStart.Y}
	directions := [2]float64{localEnd.X - localStart.X, localEnd.Y - localStart.Y}
	extents := [2]float64{rect.halfExtents.X, rect.halfExtents.Y}

	tEnter, tExit := math.Inf(-1), math.Inf(1)
	normal := geom.Vector2{}
	for axis := range origins {
		if directions[axis] == 0 {
			if math.Abs(origins[axis]) > extents[axis] {
				return segmentHit{}
			}
			continue
		}
		t1 := (-extents[axis] - origins[axis]) / directions[axis]
		t2 := (extents[axis] - origins[axis]) / directions[axis]
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tEnter {
			tEnter = t1
			// Local-space wall normal: axis unit vector, flipped to face
			// back along the ray (surface toward the shooter).
			normal = geom.Vector2{X: 1, Y: 0}
			if axis == 1 {
				normal = geom.Vector2{X: 0, Y: 1}
			}
			if directions[axis] > 0 {
				normal = normal.Mul(-1)
			}
		}
		tExit = math.Min(tExit, t2)
		if tEnter > tExit {
			return segmentHit{}
		}
	}

	if tExit < 0 || tEnter > 1 {
		return segmentHit{}
	}

	t := tEnter
	if t < 0 {
		// Segment starts inside: report the entry... i.e. the shallowest wall.
		t = 0
		normal, _ = shallowestWall(geom.Vector2{X: origins[0], Y: origins[1]}, rect.halfExtents)

	}

	return segmentHit{
		hit:   true,
		t:     t,
		point: segment.Start.Add(segment.End.Sub(segment.Start).Mul(t)),
		normal: rect.transformation.A.Mul(normal.X).
			Add(rect.transformation.B.Mul(normal.Y)), // local → world, once
	}
}

func shallowestWall(local, halfExtents geom.Vector2) (normal geom.Vector2, depth float64) {
	dx := halfExtents.X - math.Abs(local.X)
	dy := halfExtents.Y - math.Abs(local.Y)
	if dx <= dy {
		return geom.Vector2{X: math.Copysign(1, local.X), Y: 0}, dx
	}
	return geom.Vector2{X: 0, Y: math.Copysign(1, local.Y)}, dy
}
