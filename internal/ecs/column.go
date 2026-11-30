package ecs

import (
	"reflect"
	"unsafe"
)

// TypedView returns the typed slice rv as a []T view aliasing its backing
// array. The view is invalid after a structural change reallocates the column.
func TypedView[T any](rv reflect.Value) []T {
	if !rv.IsValid() {
		return nil
	}
	return unsafe.Slice((*T)(rv.UnsafePointer()), rv.Len())
}

func newColumn(typ reflect.Type, capacity int) reflect.Value {
	return reflect.MakeSlice(reflect.SliceOf(typ), 0, capacity)
}

// appendZero grows the column for typ by one zero row, extending in place
// when capacity allows. Freed tail slots are always zeroed, so the new row
// starts zeroed.
func appendZero(col reflect.Value, typ reflect.Type) reflect.Value {
	if col.Len() < col.Cap() {
		return col.Slice(0, col.Len()+1)
	}
	return reflect.Append(col, reflect.Zero(typ))
}

// appendZeros grows the column for typ by n zero rows, extending in place
// when capacity allows.
func appendZeros(col reflect.Value, typ reflect.Type, n int) reflect.Value {
	if col.Len()+n <= col.Cap() {
		return col.Slice(0, col.Len()+n)
	}
	zeros := reflect.MakeSlice(reflect.SliceOf(typ), n, n)
	return reflect.AppendSlice(col, zeros)
}

// swapRemove moves the last row into index, clears the last slot, and shrinks
// the column to last rows.
func swapRemove(col reflect.Value, typ reflect.Type, index, last int) reflect.Value {
	if index != last {
		col.Index(index).Set(col.Index(last))
	}
	col.Index(last).Set(reflect.Zero(typ))
	return col.Slice(0, last)
}
