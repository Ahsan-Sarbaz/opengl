package gles

import (
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/binding"
)

// The helpers for handing Go data to GL, with the names and shapes of go-gl's
// and of the opengl package's. Where go-gl panics -- an empty slice, a string
// without its NUL -- these accept the input instead.

// Ptr returns the address of data, which is a pointer, a slice or a uintptr
// taken as an address: Ptr(vertices), Ptr(&m[0]). nil and an empty slice give
// nil, which GL reads as "no data". It does not allocate.
//
// The address is only valid while data is reachable. Passing it straight to a
// GL call keeps it so for the length of the call.
func Ptr(data any) unsafe.Pointer { return binding.Ptr(data) }

// PtrOffset is a byte offset where GL wants a pointer, which is what a bound
// buffer's attribute and index arguments are.
func PtrOffset(offset int) unsafe.Pointer { return binding.Addr(uintptr(offset)) }

// Str returns s as a C string for the calls that take one. A string that ends
// in NUL, as go-gl requires, is used in place and costs nothing:
// GetUniformLocation(p, Str("color\x00")). Any other is copied with the NUL
// added.
func Str(s string) *uint8 { return binding.Str(s) }

// Strs returns strs as the array of C strings ShaderSource takes, adding a NUL
// to each that has none. The array stays reachable through the returned
// pointer, so free has nothing to release; it is there so code written for
// go-gl, which calls it after the GL call, keeps working.
func Strs(strs ...string) (cstrs **uint8, free func()) { return binding.Strs(strs...) }

// GoStr copies a NUL-terminated C string, which is what GetString and the info
// log calls hand back.
func GoStr(cstr *uint8) string { return binding.GoStr(cstr) }
