package ecs

import (
	"reflect"
	"unsafe"
)

type column struct {
	ptr    unsafe.Pointer
	rv     reflect.Value
	len    int
	cap    int
	size   uintptr
	typ    reflect.Type
	noPtrs bool
}

func newColumnPtr(typ reflect.Type, capacity int) *column {
	rv := reflect.MakeSlice(reflect.SliceOf(typ), 0, capacity)
	return &column{
		ptr:    unsafe.Pointer(rv.UnsafePointer()),
		rv:     rv,
		cap:    capacity,
		size:   typ.Size(),
		typ:    typ,
		noPtrs: !typeHasPointers(typ, make(map[reflect.Type]bool)),
	}
}

func (c *column) set(index int, src unsafe.Pointer) {
	if c.noPtrs {
		memmove(unsafe.Add(c.ptr, uintptr(index)*c.size), src, c.size)
		return
	}
	c.rv.Index(index).Set(reflect.NewAt(c.typ, src).Elem())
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
		if c.noPtrs {
			tail := unsafe.Add(c.ptr, uintptr(c.len)*c.size)
			clear(unsafe.Slice((*byte)(tail), uintptr(n)*c.size))
		}
		c.rv = c.rv.Slice(0, newLen)
	} else {
		newCap := max(c.cap*2, newLen, initialColumnCapacity)
		next := reflect.MakeSlice(reflect.SliceOf(c.typ), newLen, newCap)
		reflect.Copy(next, c.rv)
		c.rv = next
		c.ptr = unsafe.Pointer(next.UnsafePointer())
		c.cap = newCap
	}
	c.len = newLen
	return start
}

func (c *column) swapRemove(index int) {
	last := c.len - 1
	if c.noPtrs {
		if index != last {
			memmove(
				unsafe.Add(c.ptr, uintptr(index)*c.size),
				unsafe.Add(c.ptr, uintptr(last)*c.size),
				c.size,
			)
		}
		clear(unsafe.Slice((*byte)(unsafe.Add(c.ptr, uintptr(last)*c.size)), c.size))
	} else {
		if index != last {
			c.rv.Index(index).Set(c.rv.Index(last))
		}
		c.rv.Index(last).SetZero()
	}
	c.len--
	c.rv = c.rv.Slice(0, c.len)
}

func (c *column) slice() reflect.Value {
	return c.rv
}

func memmove(dst, src unsafe.Pointer, size uintptr) {
	dstSlice := unsafe.Slice((*byte)(dst), size)
	srcSlice := unsafe.Slice((*byte)(src), size)
	copy(dstSlice, srcSlice)
}

func typeHasPointers(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer, reflect.Interface, reflect.String:
		return true
	case reflect.Struct:
		for field := range t.Fields() {
			if typeHasPointers(field.Type, seen) {
				return true
			}
		}
	case reflect.Array:
		return typeHasPointers(t.Elem(), seen)
	}
	return false
}
