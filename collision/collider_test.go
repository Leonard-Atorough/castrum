package collision

import (
	"math"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

func TestColliderValidate(t *testing.T) {
	valid := []Collider{
		{
			shape:   rectangleShape(geom.Rect{Min: geom.Vector2{X: -1, Y: -1}, Max: geom.Vector2{X: 1, Y: 1}}),
			Offset:  geom.Vector2{X: 2, Y: 5},
			Layers:  1<<0 | 1<<31,
			Mask:    1 << 31,
			Trigger: true,
			Active:  true,
		},
		{shape: circleShape(geom.Circle{Center: geom.Vector2{X: 1, Y: 1}, Radius: 8}), Active: true},
	}
	for _, collider := range valid {
		if err := collider.Validate(); err != nil {
			t.Fatalf("valid Collider rejected: %v", err)
		}
	}

	nan := math.NaN()
	inf := math.Inf(1)
	for name, collider := range map[string]Collider{
		"zero shape":             {},
		"unknown shape kind":     {shape: shape{kind: ShapeKind(255)}},
		"inverted rect":          {shape: rectangleShape(geom.Rect{Min: geom.Vector2{X: 4, Y: 4}, Max: geom.Vector2{X: 0, Y: 2}})},
		"zero-area rect":         {shape: rectangleShape(geom.Rect{})},
		"rect NaN bound":         {shape: rectangleShape(geom.Rect{Min: geom.Vector2{X: nan}, Max: geom.Vector2{X: 2, Y: 2}})},
		"rect infinite bound":    {shape: rectangleShape(geom.Rect{Min: geom.Vector2{X: -inf}, Max: geom.Vector2{X: 2, Y: 2}})},
		"circle zero radius":     {shape: circleShape(geom.Circle{Radius: 0})},
		"circle negative radius": {shape: circleShape(geom.Circle{Radius: -1})},
		"circle NaN radius":      {shape: circleShape(geom.Circle{Radius: nan})},
		"circle NaN center":      {shape: circleShape(geom.Circle{Center: geom.Vector2{X: nan}, Radius: 1})},
		"NaN offset":             {shape: circleShape(geom.Circle{Radius: 1}), Offset: geom.Vector2{X: nan}},
	} {
		if err := collider.Validate(); err == nil {
			t.Errorf("Collider with %s should fail validation", name)
		}
	}
}

func TestColliderShapeKindAndSetters(t *testing.T) {
	var collider Collider
	if got := collider.Shape(); got != ShapeInvalid {
		t.Fatalf("zero-value shape kind = %v, want invalid", got)
	}

	if err := collider.SetRectangle(geom.Rect{
		Min: geom.Vector2{X: -2, Y: -1},
		Max: geom.Vector2{X: 2, Y: 1},
	}); err != nil {
		t.Fatalf("SetRectangle: %v", err)
	}
	if got := collider.Shape(); got != ShapeRectangle {
		t.Fatalf("rectangle shape kind = %v, want rectangle", got)
	}

	if err := collider.SetCircle(geom.Circle{Center: geom.Vector2{X: 3, Y: 4}, Radius: 2}); err != nil {
		t.Fatalf("SetCircle: %v", err)
	}
	if got := collider.Shape(); got != ShapeCircle {
		t.Fatalf("circle shape kind = %v, want circle", got)
	}

	original := collider
	if err := collider.SetCircle(geom.Circle{Radius: 0}); err == nil {
		t.Fatal("SetCircle should reject a zero radius")
	}
	if collider != original {
		t.Fatal("failed SetCircle changed the collider")
	}
	if err := collider.SetRectangle(geom.Rect{}); err == nil {
		t.Fatal("SetRectangle should reject a degenerate rectangle")
	}
	if collider != original {
		t.Fatal("failed SetRectangle changed the collider")
	}
}

func TestColliderConstructors(t *testing.T) {
	collider, err := NewCircleCollider(geom.Circle{Center: geom.Vector2{X: 10, Y: 10}, Radius: 4})
	if err != nil {
		t.Fatalf("NewCircleCollider rejected a valid circle: %v", err)
	}
	if !collider.Active {
		t.Error("constructor collider should be active")
	}
	if collider.Mask != math.MaxUint32 {
		t.Errorf("constructor mask = %#x, want every layer open", collider.Mask)
	}
	if collider.Layers != 1 || collider.Trigger || collider.Offset != (geom.Vector2{}) {
		t.Errorf("constructor defaults not as expected: %+v", collider)
	}

	rectangle, err := NewRectangleCollider(geom.Rect{
		Min: geom.Vector2{X: -2, Y: -1},
		Max: geom.Vector2{X: 2, Y: 1},
	})
	if err != nil || !rectangle.Active || rectangle.Layers != 1 || rectangle.Mask != math.MaxUint32 {
		t.Errorf("NewRectangleCollider = %+v, %v; want active collider with default filters", rectangle, err)
	}
	if _, err := NewCircleCollider(geom.Circle{}); err == nil {
		t.Error("NewCircleCollider should reject a zero radius")
	}
	if _, err := NewRectangleCollider(geom.Rect{}); err == nil {
		t.Error("NewRectangleCollider should reject a degenerate rectangle")
	}
}

func TestColliderCanCollideWith(t *testing.T) {
	player := Collider{Layers: 1 << 0, Mask: 1<<0 | 1<<2}
	wall := Collider{Layers: 1 << 2, Mask: 1<<0 | 1<<2}

	oneSided := Collider{Layers: 1 << 2, Mask: 1 << 2}
	closed := Collider{Layers: 1 << 0, Mask: 0}
	open := Collider{Layers: 1 << 3, Mask: math.MaxUint32}

	crossA := Collider{Layers: 1 << 0, Mask: 1 << 2}
	crossB := Collider{Layers: 1 << 2, Mask: 1 << 0}
	hazardAndSolid := Collider{Layers: 1<<2 | 1<<3, Mask: 1 << 0}

	if !player.CanCollideWith(wall) || !wall.CanCollideWith(player) {
		t.Error("two colliders listing each other's layers should collide")
	}
	if player.CanCollideWith(oneSided) || oneSided.CanCollideWith(player) {
		t.Error("a one-sided mask should not collide")
	}
	if closed.CanCollideWith(open) || open.CanCollideWith(closed) {
		t.Error("an empty mask should not collide with anything")
	}
	if !crossA.CanCollideWith(crossB) || !crossB.CanCollideWith(crossA) {
		t.Error("cross-listening colliders should collide")
	}
	if !hazardAndSolid.CanCollideWith(Collider{Layers: 1 << 0, Mask: 1 << 3}) {
		t.Error("a multi-layer collider should match through any shared layer")
	}
	layerless := Collider{Layers: 0, Mask: math.MaxUint32}
	if layerless.CanCollideWith(open) || open.CanCollideWith(layerless) {
		t.Error("a collider on no layer should not collide with anything")
	}
}

func TestColliderValidationAtSpawn(t *testing.T) {
	w := core.NewWorld()

	if _, err := core.Try(func() core.Entity { return w.NewEntity(Collider{shape: circleShape(geom.Circle{Radius: -8})}) }); err == nil ||
		!strings.Contains(err.Error(), "Collider") {
		t.Errorf("negative radius at spawn = %v, want an error naming Collider", err)
	}
	mustPanic(t, "World.NewEntity", func() {
		w.NewEntity(Collider{shape: circleShape(geom.Circle{Radius: -8})})
	})
	if _, err := core.Try(func() core.Entity { return w.NewEntity(Collider{}) }); err == nil {
		t.Error("nil shape at spawn should error")
	}
	mustPanic(t, "World.NewEntity", func() {
		w.NewEntity(Collider{})
	})

	collider, err := NewCircleCollider(geom.Circle{Radius: 8})
	if err != nil {
		t.Fatalf("NewCircleCollider: %v", err)
	}
	w.NewEntity(collider)
}

// The layer-number helpers build the bitmasks beginners read, and
// reject the indexes whose bits would silently shift out.
func TestLayersAndMaskHelpers(t *testing.T) {
	if got, err := Layers(); err != nil || got != 0 {
		t.Errorf("Layers() = %#x, %v; want the empty bitmask and no error", got, err)
	}
	if got, err := Mask(); err != nil || got != 0 {
		t.Errorf("Mask() = %#x, %v; want the empty mask and no error", got, err)
	}
	if got, err := Layers(0, 2, 2); err != nil || got != 1<<0|1<<2 {
		t.Errorf("Layers(0, 2, 2) = %#x, %v; want layers 0 and 2", got, err)
	}
	if got, err := Mask(0); err != nil || got != 1<<0 {
		t.Errorf("Mask(0) = %#x, %v; want layer 0 alone", got, err)
	}

	for name, layer := range map[string]int{"negative": -1, "over 31": 32} {
		for _, helper := range []struct {
			name string
			call func(int) (uint32, error)
		}{
			{"Layers", func(l int) (uint32, error) { return Layers(l) }},
			{"Mask", func(l int) (uint32, error) { return Mask(l) }},
		} {
			got, err := helper.call(layer)
			if err == nil || got != 0 {
				t.Errorf("%s with %s layer %d = %#x, %v; want an error and zero", helper.name, name, layer, got, err)
			}
		}
	}
}
