//go:build !windows

package opengl

import (
	"runtime"
	"testing"

	"github.com/oozl-ui/ccall"
)

// noopProc is a real C function that ignores whatever it is passed: getpid.
func noopProc(t *testing.T) uintptr {
	t.Helper()
	lib := "libc.so.6"
	if runtime.GOOS == "darwin" {
		lib = "/usr/lib/libSystem.B.dylib"
	}
	h, err := ccall.Open(lib)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.Lookup("getpid")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
