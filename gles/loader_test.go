package gles

import (
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/oozl-ui/ccall"
)

// fakeInit is Init against a context that reports version and nothing else,
// every other entry point an address that is never called.
// Its glGetString is a Go callback, which the binding never uses itself: see
// the opengl package's loader_test.go for why it runs on a stack that is held.
func fakeInit(t *testing.T, version string) []string {
	t.Helper()
	v := append([]byte(version), 0)
	getString := ccall.NewCallback(func(name uintptr) uintptr {
		if uint32(name) == VERSION {
			return uintptr(unsafe.Pointer(&v[0]))
		}
		return 0
	})
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	var missing []string
	onHeldStack(0, func() {
		missing = Init(func(name string) uintptr {
			switch name {
			case "glGetString":
				return getString
			case "glGetIntegerv", "glGetStringi":
				return 0 // no extension list, and nothing called at the fake address
			}
			return 0x1000
		})
	})
	runtime.KeepAlive(v)
	return missing
}

// onHeldStack calls f with 64 KiB of the goroutine's stack held under it. Go
// shrinks no stack that is over a quarter used, and there is room for f, so the
// stack stays where it is. Growing it in advance and holding the collector off
// is not enough: a shrink an earlier collection asked for may still be due.
//
//go:noinline
func onHeldStack(n int, f func()) byte {
	var held [64 << 10]byte
	held[n%len(held)] = 1
	f()
	return held[(n+1)%len(held)]
}

func TestSupportedBeforeInit(t *testing.T) {
	t.Cleanup(table.Save())
	if Supported("glDrawArrays") || MustSupport("glDrawArrays") == nil {
		t.Error("glDrawArrays is supported before Init")
	}
	if m := MissingBelow(2.0); !slices.Contains(m, "glDrawArrays") {
		t.Errorf("MissingBelow(2.0) before Init = %v, want every ES 2.0 entry point", m)
	}
}

func TestInitReadsESVersions(t *testing.T) {
	t.Cleanup(table.Save())
	for _, c := range []struct {
		version string
		want    float64
	}{
		{"OpenGL ES 3.2 NVIDIA 550.54", 3.2},
		{"OpenGL ES 3.0.0 (ANGLE 2.1.1 git hash: fbf66f49c7cc)", 3.0},
		{"OpenGL ES 2.0 Mesa 24.0", 2.0},
		{"4.6.0 NVIDIA 550.54", 0}, // a desktop context
		{"", 0},
	} {
		fakeInit(t, c.version)
		if got := ContextVersion(); got != c.want {
			t.Errorf("%q: ContextVersion = %v, want %v", c.version, got, c.want)
		}
	}
	fakeInit(t, "OpenGL ES 3.2 Mesa")
	if !Supported("glDebugMessageCallback") {
		t.Error("ES 3.2 lacks glDebugMessageCallback")
	}
	// Again, against an older context: what only 3.2 has is gone.
	fakeInit(t, "OpenGL ES 3.0 Mesa")
	if Supported("glDebugMessageCallback") || pDebugMessageCallback != 0 || !Supported("glBlitFramebuffer") {
		t.Error("a second Init kept what the first context had")
	}
	if m := MissingBelow(3.0); !slices.Equal(m, []string{"glGetIntegerv", "glGetStringi"}) {
		t.Errorf("MissingBelow(3.0) = %v, want only the two the fake has no address for", m)
	}
}

func TestUnresolvedPanicsNamingIt(t *testing.T) {
	t.Cleanup(table.Save())
	pDrawArrays = 0
	defer func() {
		if r, _ := recover().(string); !strings.Contains(r, "glDrawArrays") || !strings.HasPrefix(r, "gles: ") {
			t.Errorf("panic %q does not name glDrawArrays", r)
		}
	}()
	DrawArrays(TRIANGLES, 0, 3)
}

func TestCallsDoNotAllocate(t *testing.T) {
	t.Cleanup(table.Save())
	noop := noopProc(t)
	pDrawArrays, pUniform4f, pBufferData, pGetIntegerv, pTexSubImage3D = noop, noop, noop, noop, noop
	verts := make([]float32, 12)
	n := testing.AllocsPerRun(1000, func() {
		DrawArrays(TRIANGLES, 0, 3)
		Uniform4f(1, 0.5, 0.25, 0.125, 1)
		BufferData(ARRAY_BUFFER, len(verts)*4, Ptr(verts), STATIC_DRAW)
		var v int32
		GetIntegerv(MAX_TEXTURE_SIZE, &v)
		TexSubImage3D(TEXTURE_3D, 0, 0, 0, 0, 1, 1, 1, RGBA, UNSIGNED_BYTE, Ptr(&v))
	})
	if n != 0 {
		t.Errorf("%v allocations a run, want 0", n)
	}
}
