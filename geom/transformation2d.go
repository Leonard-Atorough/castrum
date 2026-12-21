package geom

import "math"

// Transformation2D represents an affine transform that maps [Vector2] values using two basis vectors and a translation.
//
// For a point p, it computes A*p.X + B*p.Y + T.
type Transformation2D struct {
	// A is the basis vector for the x-coordinate.
	A Vector2 `json:"a"`
	// B is the basis vector for the y-coordinate.
	B Vector2 `json:"b"`
	// T is the translation vector.
	T Vector2 `json:"t"`
}

// NewTransformation2D constructs a transformation from position, rotation in radians, and scale.
func NewTransformation2D(position Vector2, rotation float64, scale Vector2) Transformation2D {
	sin, cos := math.Sincos(rotation)
	return Transformation2D{
		A: Vector2{X: cos * scale.X, Y: sin * scale.X},
		B: Vector2{X: -sin * scale.Y, Y: cos * scale.Y},
		T: position,
	}
}

// Identity returns an identity transform.
func Identity() Transformation2D {
	return Transformation2D{
		A: Vector2{X: 1, Y: 0},
		B: Vector2{X: 0, Y: 1},
		T: Vector2{X: 0, Y: 0},
	}
}

// Lerp returns the component-wise linear interpolation of t and o by alpha:
// the basis vectors and translation lerp independently. alpha is not clamped.
// Lerp interpolates two transforms as position, rotation, and scale: position
// and scale lerp linearly and rotation takes the shortest arc, so rotating
// poses do not shrink mid-interpolation. Both inputs are decomposed with
// [Transformation2D.FromMatrix], so shear is approximated away.
func (t Transformation2D) Lerp(o Transformation2D, alpha float64) Transformation2D {
	tPos, tRot, tScale := t.FromMatrix()
	oPos, oRot, oScale := o.FromMatrix()
	d := oRot - tRot
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	return NewTransformation2D(tPos.Lerp(oPos, alpha), tRot+d*alpha, tScale.Lerp(oScale, alpha))
}

// FromMatrix extracts position from t's translation and rotation from the
// angle of basis vector A. It uses the magnitudes of A and B for the scales,
// negating scale.Y when the determinant is negative. It cannot represent
// shear, so the reconstructed transform may differ from t. A singular
// input can still have two nonzero scale components when its basis vectors
// are parallel.
func (t Transformation2D) FromMatrix() (position Vector2, rotation float64, scale Vector2) {
	scale.X = math.Hypot(t.A.X, t.A.Y)
	scale.Y = math.Hypot(t.B.X, t.B.Y)
	rotation = math.Atan2(t.A.Y, t.A.X)
	if t.Determinant() < 0 {
		scale.Y = -scale.Y
	}
	position = t.T
	return
}

// MapPoint transforms v by t's basis vectors and translation.
func (t Transformation2D) MapPoint(v Vector2) Vector2 {
	return t.A.Mul(v.X).Add(t.B.Mul(v.Y)).Add(t.T)
}

// Concat returns the composition that applies t before o.
func (t Transformation2D) Concat(o Transformation2D) Transformation2D {
	return Transformation2D{
		A: o.A.Mul(t.A.X).Add(o.B.Mul(t.A.Y)),
		B: o.A.Mul(t.B.X).Add(o.B.Mul(t.B.Y)),
		T: o.A.Mul(t.T.X).Add(o.B.Mul(t.T.Y)).Add(o.T),
	}
}

// Inverse returns the inverse of t and reports false if the determinant is zero.
func (t Transformation2D) Inverse() (Transformation2D, bool) {
	det := t.Determinant()
	if det == 0 {
		return Transformation2D{}, false
	}
	inv := Transformation2D{
		A: Vector2{X: t.B.Y / det, Y: -t.A.Y / det},
		B: Vector2{X: -t.B.X / det, Y: t.A.X / det},
	}
	inv.T = inv.A.Mul(-t.T.X).Add(inv.B.Mul(-t.T.Y))
	return inv, true
}

// Determinant returns the determinant of t's basis.
func (t Transformation2D) Determinant() float64 {
	return t.A.X*t.B.Y - t.A.Y*t.B.X
}

// Translate returns t translated by v.
func (t Transformation2D) Translate(v Vector2) Transformation2D {
	return Transformation2D{A: t.A, B: t.B, T: t.T.Add(v)}
}

// Scale returns t scaled component-wise, including its translation.
func (t Transformation2D) Scale(s Vector2) Transformation2D {
	return Transformation2D{A: t.A.MulV(s), B: t.B.MulV(s), T: t.T.MulV(s)}
}

// Rotate returns t with its basis rotated by theta radians, leaving its translation unchanged.
func (t Transformation2D) Rotate(theta float64) Transformation2D {
	sin, cos := math.Sincos(theta)
	return Transformation2D{
		A: Vector2{X: cos*t.A.X - sin*t.A.Y, Y: sin*t.A.X + cos*t.A.Y},
		B: Vector2{X: cos*t.B.X - sin*t.B.Y, Y: sin*t.B.X + cos*t.B.Y},
		T: t.T,
	}
}

func (t Transformation2D) Rotation() float64 {
	return math.Atan2(t.A.Y, t.A.X)
}
