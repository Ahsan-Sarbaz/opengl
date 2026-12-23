package opengl

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/oozl-ui/ccall"
)

// withContext makes a context with CGL and no window, and resolves the package
// against it with DefaultProcAddress.
func withContext(t *testing.T, f func()) { withCGL(t, cglCore41, f) }

func withCGL(t *testing.T, profile int32, f func()) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// CGL is in the framework DefaultProcAddress opens, so a 0 here is the
	// loader failing, not a machine without GL.
	cgl := func(name string) uintptr {
		p := DefaultProcAddress(name)
		if p == 0 {
			t.Fatalf("DefaultProcAddress(%q) = 0", name)
		}
		return p
	}
	attrs := [...]int32{99, profile, 0} // kCGLPFAOpenGLProfile
	var pf, ctx uintptr
	var n int32
	if e := new(ccall.Frame).Call3(cgl("CGLChoosePixelFormat"), uintptr(unsafe.Pointer(&attrs[0])), uintptr(unsafe.Pointer(&pf)), uintptr(unsafe.Pointer(&n))); int32(e) != 0 || pf == 0 {
		t.Skipf("CGLChoosePixelFormat: error %d", int32(e))
	}
	defer new(ccall.Frame).Call1(cgl("CGLDestroyPixelFormat"), pf)
	if e := new(ccall.Frame).Call3(cgl("CGLCreateContext"), pf, 0, uintptr(unsafe.Pointer(&ctx))); int32(e) != 0 {
		t.Skipf("CGLCreateContext: error %d", int32(e))
	}
	defer new(ccall.Frame).Call1(cgl("CGLDestroyContext"), ctx)
	current := cgl("CGLSetCurrentContext")
	new(ccall.Frame).Call1(current, ctx)
	defer new(ccall.Frame).Call1(current, 0)
	Init(DefaultProcAddress)
	f()
}

const (
	cglCore41 = 0x4100 // kCGLOGLPVersion_GL4_Core
	cglLegacy = 0x1000 // kCGLOGLPVersion_Legacy
)

// A legacy context is GL 2.1 on macOS, and the framework exports 4.1 to it
// anyway: what Init keeps has to come from the version, not the exports.
func TestLegacyContextKeepsOnly21(t *testing.T) {
	saveTable(t)
	withCGL(t, cglLegacy, func() {
		if v := ContextVersion(); v != 2.1 {
			t.Fatalf("ContextVersion = %v, want 2.1", v)
		}
		if DefaultProcAddress("glGenVertexArrays") == 0 {
			t.Skip("the framework no longer exports glGenVertexArrays")
		}
		if Supported("glGenVertexArrays") != HasExtension("GL_ARB_vertex_array_object") {
			t.Error("glGenVertexArrays resolved on a 2.1 context without GL_ARB_vertex_array_object")
		}
		// GL_EXT_draw_buffers2, which the registry marks for the compatibility
		// profile, provides a command the core binding has through another.
		if Supported("glEnableIndexedEXT") != HasExtension("GL_EXT_draw_buffers2") {
			t.Errorf("glEnableIndexedEXT kept %v, GL_EXT_draw_buffers2 listed %v", Supported("glEnableIndexedEXT"), HasExtension("GL_EXT_draw_buffers2"))
		}
		// Core in 1.1, out of the core profile from 3.2 until 4.3.
		if !Supported("glGetPointerv") {
			t.Error("glGetPointerv is GL 1.1 and was not kept on a 2.1 context")
		}
		if missing := MissingBelow(2.1); len(missing) > 0 {
			t.Errorf("MissingBelow(2.1) = %v", missing)
		}
		if !strings.HasPrefix(GoStr(GetString(VERSION)), "2.1") {
			t.Errorf("GL_VERSION %q", GoStr(GetString(VERSION)))
		}
	})
}
