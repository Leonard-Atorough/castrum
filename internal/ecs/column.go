package ecs

import (
	"reflect"
	"unsafe"
)

type column struct {
	ptr  unsafe.Pointer // *T, pointer to the first element of the column
	rv   reflect.Value  // slice header aliasing ptr; len kept in sync. Cold-path reflect access only.
	len  int
	cap  int
	size uintptr // size of each element in the column (i.e., sizeof(T))
	typ  reflect.Type
}

func newColumnPtr(typ reflect.Type, capacity int) *column {
	slice := reflect.MakeSlice(reflect.SliceOf(typ), 0, capacity)
	return &column{
		ptr:  unsafe.Pointer(slice.Pointer()),
		rv:   slice,
		len:  0,
		cap:  capacity,
		size: typ.Size(),
		typ:  typ,
	}
}

func (c *column) set(index int, src unsafe.Pointer) {
	dst := unsafe.Add(c.ptr, uintptr(index)*c.size)
	memmove(dst, src, c.size)
}

func (c *column) at[T any](index int) *T {
	return (*T)(unsafe.Add(c.ptr, uintptr(index)*c.size))
}

func (c *column) view[T any]() []T {
	return unsafe.Slice((*T)(c.ptr), c.len)
}

func (c *column) grow(n int) int {
	start := c.len
	newLen := c.len + n
	if newLen <= c.cap {
		tail := unsafe.Add(c.ptr, uintptr(c.len)*c.size)
		clear(unsafe.Slice((*byte)(tail), uintptr(n)*c.size))
		c.len = newLen
		c.rv = c.rv.Slice(0, newLen)
		return start
	}
	newCap := max(c.cap*2, newLen, initialColumnCapacity)
	buf := make([]byte, uintptr(newCap)*c.size)
	newPtr := unsafe.Pointer(unsafe.SliceData(buf))
	if c.ptr != nil {
		memmove(newPtr, c.ptr, uintptr(c.len)*c.size)
	}
	c.ptr = newPtr
	c.cap = newCap
	c.len = newLen
	// Rebuild the slice header once per realloc: reinterpret as *[newCap]T.
	c.rv = reflect.NewAt(reflect.ArrayOf(newCap, c.typ), newPtr).Elem().Slice(0, newLen)
	return start
}

func (c *column) swapRemove(index int) {
	last := c.len - 1
	if index != last {
		memmove(
			unsafe.Add(c.ptr, uintptr(index)*c.size),
			unsafe.Add(c.ptr, uintptr(last)*c.size),
			c.size,
		)
	}
	// Clear the last element after swapping to maintain zeroed tail invariant.
	clear(unsafe.Slice((*byte)(unsafe.Add(c.ptr, uintptr(last)*c.size)), c.size))
	c.len--
	c.rv = c.rv.Slice(0, c.len)
}

// slice returns the cached reflect slice header over the raw memory.
// Cold path only — used by the reflect.Type-keyed archetype methods.
func (c *column) slice() reflect.Value {
	return c.rv
}

func memmove(dst, src unsafe.Pointer, size uintptr) {
	dstSlice := unsafe.Slice((*byte)(dst), size)
	srcSlice := unsafe.Slice((*byte)(src), size)
	copy(dstSlice, srcSlice)
}
