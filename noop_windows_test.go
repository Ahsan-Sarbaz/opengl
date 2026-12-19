package opengl

import (
	"syscall"
	"testing"
)

// noopProc is a real C function that ignores whatever it is passed:
// GetCurrentProcessId.
func noopProc(t *testing.T) uintptr {
	t.Helper()
	h, err := syscall.LoadLibrary("kernel32.dll")
	if err != nil {
		t.Fatal(err)
	}
	p, err := syscall.GetProcAddress(h, "GetCurrentProcessId")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
