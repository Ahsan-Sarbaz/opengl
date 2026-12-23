package binding

import (
	"reflect"
	"runtime"
	"strings"
	"unsafe"
)

// Ptr returns the address of data: a pointer, the first element of a slice, or
// a uintptr taken as an address. nil, and an empty slice, give nil.
//
// data does not escape, so neither the call nor the interface allocates.
func Ptr(data any) unsafe.Pointer {
	if data == nil {
		return nil
	}
	switch v := reflect.ValueOf(data); v.Kind() {
	case reflect.Pointer, reflect.UnsafePointer:
		return v.UnsafePointer()
	case reflect.Uintptr:
		return Addr(uintptr(v.Uint()))
	case reflect.Slice:
		if v.Len() == 0 {
			return nil
		}
		return v.UnsafePointer()
	default:
		// v.Type, not %T: formatting data would move it to the heap.
		panic("Ptr: " + v.Type().String() + " is not a pointer, a slice or a uintptr")
	}
}

// Addr turns an address that never was a Go pointer -- a C return, a buffer
// offset -- into an unsafe.Pointer. The indirection keeps go vet's unsafeptr
// check quiet, which cannot tell this case from the one it protects against.
func Addr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

// Str returns s as a C string. One that already ends in NUL, as a constant
// written "name\x00" does, is used in place and costs nothing; any other is
// copied with the NUL added.
func Str(s string) *uint8 {
	if strings.HasSuffix(s, "\x00") {
		return unsafe.StringData(s)
	}
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// GoStr copies a NUL-terminated C string. nil gives "".
func GoStr(p *uint8) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint8)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Strs returns strs as an array of C strings, each copied with a NUL added if
// it has none. The copies stay reachable through the returned pointer, so free
// only has to be called after the GL call, never before; it is there for the
// same call shape as other bindings.
func Strs(strs ...string) (cstrs **uint8, free func()) {
	if len(strs) == 0 {
		return nil, func() {}
	}
	ptrs := make([]*uint8, len(strs))
	for i, s := range strs {
		if !strings.HasSuffix(s, "\x00") {
			s += "\x00"
		}
		ptrs[i] = unsafe.StringData(s)
	}
	return &ptrs[0], func() { runtime.KeepAlive(ptrs) }
}

// Bool is a GLboolean argument.
func Bool(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
