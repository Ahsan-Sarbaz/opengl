package opengl

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/ccall"
	"github.com/ebitengine/purego"
)

// withContext makes a desktop core context through EGL with no surface, and
// resolves the package against it with DefaultProcAddress: libGL, then
// glXGetProcAddressARB, the same path a GLX program takes.
func withContext(t *testing.T, f func()) {
	t.Helper()
	egl, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("no libEGL: %v", err)
	}
	sym := func(name string) uintptr {
		p, err := purego.Dlsym(egl, name)
		if err != nil {
			t.Skipf("%s: %v", name, err)
		}
		return p
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const (
		none, platformSurfaceless                 = 0x3038, 0x31DD // EGL_PLATFORM_SURFACELESS_MESA
		renderable, openglBit, surfaceType, pbuf  = 0x3040, 0x8, 0x3033, 0x1
		openglAPI, major, minor, profile, coreBit = 0x30A2, 0x3098, 0x30FB, 0x30FD, 0x1
	)
	dpy := new(ccall.Frame).Call3(sym("eglGetPlatformDisplay"), platformSurfaceless, 0, 0)
	if dpy == 0 || new(ccall.Frame).Call3(sym("eglInitialize"), dpy, 0, 0)&0xffffffff == 0 {
		t.Skip("no surfaceless EGL display")
	}
	defer new(ccall.Frame).Call1(sym("eglTerminate"), dpy)
	new(ccall.Frame).Call1(sym("eglBindAPI"), openglAPI)
	cfgAttrs := [...]int32{renderable, openglBit, surfaceType, pbuf, none}
	var cfg uintptr
	var n int32
	new(ccall.Frame).Call5(sym("eglChooseConfig"), dpy, uintptr(unsafe.Pointer(&cfgAttrs[0])), uintptr(unsafe.Pointer(&cfg)), 1, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		t.Skip("no desktop GL config")
	}
	ctxAttrs := [...]int32{major, 3, minor, 3, profile, coreBit, none}
	ctx := new(ccall.Frame).Call4(sym("eglCreateContext"), dpy, cfg, 0, uintptr(unsafe.Pointer(&ctxAttrs[0])))
	if ctx == 0 {
		t.Skip("no 3.3 core context")
	}
	defer new(ccall.Frame).Call2(sym("eglDestroyContext"), dpy, ctx)
	makeCurrent := sym("eglMakeCurrent")
	if new(ccall.Frame).Call4(makeCurrent, dpy, 0, 0, ctx)&0xffffffff == 0 {
		t.Skip("eglMakeCurrent failed")
	}
	defer new(ccall.Frame).Call4(makeCurrent, dpy, 0, 0, 0)
	Init(DefaultProcAddress)
	f()
}

// glXGetProcAddress answers for any name, so an address is not an answer:
// Init has to be the one deciding.
func TestGLXAnswersForAnything(t *testing.T) {
	saveTable(t)
	withContext(t, func() {
		if DefaultProcAddress("glNoSuchEntryPointXYZ") == 0 {
			t.Skip("this libGL returns 0 for a name it does not know")
		}
		if DefaultProcAddress("glDrawVkImageNV") == 0 || HasExtension("GL_NV_draw_vulkan_image") {
			t.Skip("glDrawVkImageNV is really there")
		}
		if Supported("glDrawVkImageNV") {
			t.Error("Init kept glDrawVkImageNV because glXGetProcAddress answered for it")
		}
	})
}
