package ecs

import (
	"reflect"
	"runtime"
	"testing"
	"unsafe"
)

type colRow struct{ X, Y int }

func newTestColumn(capacity int) *column {
	return newColumnPtr(reflect.TypeFor[colRow](), capacity)
}

// tailBytes returns the zeroed-tail invariant region [len, cap) as bytes.
func tailBytes(c *column) []byte {
	return unsafe.Slice((*byte)(unsafe.Add(c.ptr, uintptr(c.len)*c.size)), uintptr(c.cap-c.len)*c.size)
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

func TestColumnGrowInPlaceZeroesNewSlots(t *testing.T) {
	c := newTestColumn(8)
	start := c.grow(3)
	if start != 0 || c.len != 3 {
		t.Fatalf("grow(3) = start %d, len %d; want 0, 3", start, c.len)
	}
	if !allZero(tailBytes(c)) {
		t.Fatal("tail [len, cap) must be zeroed after in-place grow")
	}

	// Grow again into remaining capacity: start is the old len.
	start = c.grow(2)
	if start != 3 || c.len != 5 {
		t.Fatalf("grow(2) = start %d, len %d; want 3, 5", start, c.len)
	}
}

func TestColumnGrowReallocPreservesDataAndZeroesTail(t *testing.T) {
	c := newTestColumn(2)
	c.grow(2)
	c.set(0, unsafe.Pointer(&colRow{X: 1, Y: 2}))
	c.set(1, unsafe.Pointer(&colRow{X: 3, Y: 4}))

	start := c.grow(3) // forces realloc: newLen 5 > cap 2
	if start != 2 || c.len != 5 || c.cap < 5 {
		t.Fatalf("after realloc: start %d len %d cap %d; want 2, 5, >=5", start, c.len, c.cap)
	}
	if got := c.at[colRow](0); *got != (colRow{X: 1, Y: 2}) {
		t.Errorf("row 0 = %v after realloc, want {1 2}", *got)
	}
	if got := c.at[colRow](1); *got != (colRow{X: 3, Y: 4}) {
		t.Errorf("row 1 = %v after realloc, want {3 4}", *got)
	}
	if !allZero(tailBytes(c)) {
		t.Error("tail [len, cap) must be zeroed after realloc")
	}
}

func TestColumnSetAndAtAlias(t *testing.T) {
	c := newTestColumn(4)
	c.grow(2)
	c.set(1, unsafe.Pointer(&colRow{X: 9, Y: 8}))

	// at returns a pointer into the column: writes through it are visible via set-side reads.
	if got := c.at[colRow](1); *got != (colRow{X: 9, Y: 8}) {
		t.Fatalf("at(1) = %v, want {9 8}", *got)
	}
	c.at[colRow](1).X = 42
	view := c.view[colRow]()
	if view[1].X != 42 {
		t.Fatalf("write through at not visible in view: %v", view[1])
	}
	if len(view) != c.len {
		t.Fatalf("view len = %d, want %d", len(view), c.len)
	}
}

type colPtrRow struct{ Data []byte }

func fillPtrRow(c *column, index int, s string) {
	c.set(index, unsafe.Pointer(&colPtrRow{Data: []byte(s)}))
}

func TestColumnReallocKeepsPointersAlive(t *testing.T) {
	c := newColumnPtr(reflect.TypeFor[colPtrRow](), 2)
	c.grow(2)
	fillPtrRow(c, 0, "payload-0")
	fillPtrRow(c, 1, "payload-1")

	c.grow(4)
	fillPtrRow(c, 5, "payload-5")
	runtime.GC()
	runtime.GC()

	if got := c.at[colPtrRow](0); got == nil || string(got.Data) != "payload-0" {
		t.Fatalf("row 0 lost across realloc+GC: %v", got)
	}
	if got := c.at[colPtrRow](1); got == nil || string(got.Data) != "payload-1" {
		t.Fatalf("row 1 lost across realloc+GC: %v", got)
	}
	c.swapRemove(0)
	runtime.GC()
	if got := c.at[colPtrRow](0); got == nil || string(got.Data) != "payload-5" {
		t.Fatalf("swapped row lost after swapRemove+GC: %v", got)
	}
}

func TestColumnSwapRemove(t *testing.T) {
	c := newTestColumn(8)
	c.grow(3)
	c.set(0, unsafe.Pointer(&colRow{X: 1}))
	c.set(1, unsafe.Pointer(&colRow{X: 2}))
	c.set(2, unsafe.Pointer(&colRow{X: 3}))

	// Remove middle: last row moves into the hole, tail slot zeroed, len shrinks.
	c.swapRemove(1)
	if c.len != 2 {
		t.Fatalf("len = %d, want 2", c.len)
	}
	if got := c.at[colRow](1); *got != (colRow{X: 3}) {
		t.Errorf("row 1 after swap = %v, want {3 0}", *got)
	}
	if !allZero(tailBytes(c)) {
		t.Error("tail must be zeroed after swapRemove")
	}

	// Remove last: no move, just zero + shrink.
	c.swapRemove(1)
	if c.len != 1 || c.at[colRow](0).X != 1 {
		t.Fatalf("after removing last: len %d row0 %v, want 1 {1 0}", c.len, *c.at[colRow](0))
	}
	if !allZero(tailBytes(c)) {
		t.Error("tail must be zeroed after removing last row")
	}
}
