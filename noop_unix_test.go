//go:build !windows

package opengl

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
)

// noopProc is a real C function that ignores whatever it is passed: getpid.
func noopProc(t *testing.T) uintptr {
	t.Helper()
	lib := "libc.so.6"
	if runtime.GOOS == "darwin" {
		lib = "/usr/lib/libSystem.B.dylib"
	}
	h, err := purego.Dlopen(lib, purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	p, err := purego.Dlsym(h, "getpid")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
