package geom

import (
	"math"
	"testing"
)

func transformationAlmostEqual(a, b Transformation2D) bool {
	return vecAlmostEqual(a.A, b.A) &&
		vecAlmostEqual(a.B, b.B) &&
		vecAlmostEqual(a.T, b.T)
}

func TestNewTransformation2D(t *testing.T) {
	tests := []struct {
		name     string
		position Vector2
		rotation float64
		scale    Vector2
		want     Transformation2D
	}{
		{
			name:     "scale without rotation",
			position: Vector2{X: 4, Y: -2},
			scale:    Vector2{X: 2, Y: 3},
			want: Transformation2D{
				A: Vector2{X: 2},
				B: Vector2{Y: 3},
				T: Vector2{X: 4, Y: -2},
			},
		},
		{
			name:     "positive quarter turn",
			rotation: math.Pi / 2,
			scale:    Vector2{X: 2, Y: 3},
			want: Transformation2D{
				A: Vector2{Y: 2},
				B: Vector2{X: -3},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewTransformation2D(tt.position, tt.rotation, tt.scale)
			if !transformationAlmostEqual(got, tt.want) {
				t.Errorf("NewTransformation2D() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestIdentity(t *testing.T) {
	want := Transformation2D{
		A: Vector2{X: 1},
		B: Vector2{Y: 1},
	}
	if got := Identity(); !transformationAlmostEqual(got, want) {
		t.Errorf("Identity() = %+v, want %+v", got, want)
	}
}

func TestTransformation2D_MapPoint(t *testing.T) {
	tests := []struct {
		name string
		t    Transformation2D
		p    Vector2
		want Vector2
	}{
		{
			name: "basis vectors and translation",
			t: Transformation2D{
				A: Vector2{X: 2, Y: 1},
				B: Vector2{X: -1, Y: 3},
				T: Vector2{X: 4, Y: -2},
			},
			p:    Vector2{X: 5, Y: 2},
			want: Vector2{X: 12, Y: 9},
		},
		{
			name: "identity",
			t:    Identity(),
			p:    Vector2{X: -3, Y: 7},
			want: Vector2{X: -3, Y: 7},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.t.MapPoint(tt.p); !vecAlmostEqual(got, tt.want) {
				t.Errorf("MapPoint(%v) = %v, want %v", tt.p, got, tt.want)
			}
		})
	}
}

func TestTransformation2D_Concat(t *testing.T) {
	translation := Transformation2D{
		A: Vector2{X: 1},
		B: Vector2{Y: 1},
		T: Vector2{X: 3, Y: 4},
	}
	scaleAndTranslation := Transformation2D{
		A: Vector2{X: 2},
		B: Vector2{Y: 3},
		T: Vector2{X: 1, Y: -2},
	}
	tests := []struct {
		name string
		t    Transformation2D
		o    Transformation2D
		want Transformation2D
	}{
		{
			name: "identity before transform",
			t:    Identity(),
			o:    scaleAndTranslation,
			want: scaleAndTranslation,
		},
		{
			name: "identity after transform",
			t:    translation,
			o:    Identity(),
			want: translation,
		},
		{
			name: "applies receiver before argument",
			t:    translation,
			o:    scaleAndTranslation,
			want: Transformation2D{
				A: Vector2{X: 2},
				B: Vector2{Y: 3},
				T: Vector2{X: 7, Y: 10},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.t.Concat(tt.o)
			if !transformationAlmostEqual(got, tt.want) {
				t.Errorf("Concat() = %+v, want %+v", got, tt.want)
			}
		})
	}

	point := Vector2{X: 5, Y: 7}
	got := translation.Concat(scaleAndTranslation).MapPoint(point)
	want := Vector2{X: 17, Y: 31}
	if !vecAlmostEqual(got, want) {
		t.Errorf("Concat().MapPoint(%v) = %v, want %v", point, got, want)
	}
}

func TestTransformation2D_Determinant(t *testing.T) {
	tests := []struct {
		name string
		t    Transformation2D
		want float64
	}{
		{name: "identity", t: Identity(), want: 1},
		{
			name: "non-orthogonal basis",
			t: Transformation2D{
				A: Vector2{X: 2, Y: 3},
				B: Vector2{X: 4, Y: 5},
			},
			want: -2,
		},
		{
			name: "reflection",
			t: Transformation2D{
				A: Vector2{X: -1},
				B: Vector2{Y: 1},
			},
			want: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.t.Determinant(); !almostEqual(got, tt.want) {
				t.Errorf("Determinant() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTransformation2D_Inverse(t *testing.T) {
	tests := []struct {
		name string
		t    Transformation2D
		want Transformation2D
		ok   bool
	}{
		{
			name: "invertible affine transform",
			t: Transformation2D{
				A: Vector2{X: 2, Y: 1},
				B: Vector2{X: 1, Y: 1},
				T: Vector2{X: 3, Y: 4},
			},
			want: Transformation2D{
				A: Vector2{X: 1, Y: -1},
				B: Vector2{X: -1, Y: 2},
				T: Vector2{X: 1, Y: -5},
			},
			ok: true,
		},
		{
			name: "singular basis",
			t: Transformation2D{
				A: Vector2{X: 1, Y: 2},
				B: Vector2{X: 2, Y: 4},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.t.Inverse()
			if ok != tt.ok {
				t.Fatalf("Inverse() ok = %v, want %v", ok, tt.ok)
			}
			if ok && !transformationAlmostEqual(got, tt.want) {
				t.Errorf("Inverse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTransformation2D_Translate(t *testing.T) {
	transform := Transformation2D{
		A: Vector2{X: 2, Y: 1},
		B: Vector2{X: -1, Y: 3},
		T: Vector2{X: 4, Y: -2},
	}
	want := transform
	want.T = Vector2{X: 7, Y: 2}

	if got := transform.Translate(Vector2{X: 3, Y: 4}); !transformationAlmostEqual(got, want) {
		t.Errorf("Translate() = %+v, want %+v", got, want)
	}
}

func TestTransformation2D_Scale(t *testing.T) {
	transform := Transformation2D{
		A: Vector2{X: 2, Y: 3},
		B: Vector2{X: -1, Y: 6},
		T: Vector2{X: 7, Y: -2},
	}
	want := Transformation2D{
		A: Vector2{X: 8, Y: 15},
		B: Vector2{X: -4, Y: 30},
		T: Vector2{X: 28, Y: -10},
	}

	if got := transform.Scale(Vector2{X: 4, Y: 5}); !transformationAlmostEqual(got, want) {
		t.Errorf("Scale() = %+v, want %+v", got, want)
	}
}

func TestTransformation2D_Rotate(t *testing.T) {
	transform := Transformation2D{
		A: Vector2{X: 2},
		B: Vector2{Y: 3},
		T: Vector2{X: 4, Y: -5},
	}
	want := Transformation2D{
		A: Vector2{Y: 2},
		B: Vector2{X: -3},
		T: Vector2{X: 4, Y: -5},
	}

	if got := transform.Rotate(math.Pi / 2); !transformationAlmostEqual(got, want) {
		t.Errorf("Rotate() = %+v, want %+v", got, want)
	}
}

func TestTransformation2D_Lerp(t *testing.T) {
	a := NewTransformation2D(Vector2{}, 0, Vector2{X: 1, Y: 1})
	b := NewTransformation2D(Vector2{X: 10}, math.Pi/2, Vector2{X: 1, Y: 1})
	half := a.Lerp(b, 0.5)
	pos, rot, scale := half.FromMatrix()
	if pos != (Vector2{X: 5}) || math.Abs(rot-math.Pi/4) > 1e-9 || scale != (Vector2{X: 1, Y: 1}) {
		t.Errorf("Lerp(0.5) = pos %v rot %v scale %v, want (5,0) pi/4 (1,1): rotation must not shrink scale", pos, rot, scale)
	}
	if got := a.Lerp(b, 0); !transformationAlmostEqual(got, a) {
		t.Errorf("Lerp(0) = %+v, want %+v", got, a)
	}
	if got := a.Lerp(b, 1); !transformationAlmostEqual(got, b) {
		t.Errorf("Lerp(1) = %+v, want %+v", got, b)
	}
	// Shortest arc: 350deg -> 10deg goes through 0, not the long way.
	c := NewTransformation2D(Vector2{}, 350.0*math.Pi/180, Vector2{X: 1, Y: 1})
	d := NewTransformation2D(Vector2{}, 10.0*math.Pi/180, Vector2{X: 1, Y: 1})
	_, midRot, _ := c.Lerp(d, 0.5).FromMatrix()
	if math.Abs(midRot) > 1e-9 {
		t.Errorf("shortest-arc midpoint rot = %v, want 0", midRot)
	}
}
