package ecs

import (
	"reflect"
	"testing"
)

func TestTypedView(t *testing.T) {
	type row struct{ X int }
	typ := reflect.TypeFor[row]()

	t.Run("invalid column returns nil", func(t *testing.T) {
		if got := TypedView[row](reflect.Value{}); got != nil {
			t.Fatalf("TypedView(invalid) = %v, want nil", got)
		}
	})

	t.Run("view aliases backing array", func(t *testing.T) {
		col := appendZeros(newColumn(typ, 1), typ, 1)
		view := TypedView[row](col)
		view[0] = row{X: 7}
		if got := col.Index(0).Interface().(row).X; got != 7 {
			t.Fatalf("write through view not visible in column: got %d, want 7", got)
		}
	})

	t.Run("view tracks growth", func(t *testing.T) {
		col := appendZeros(newColumn(typ, 1), typ, 3)
		if got := len(TypedView[row](col)); got != 3 {
			t.Fatalf("len after growth = %d, want 3", got)
		}
	})
}
