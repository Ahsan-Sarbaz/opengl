package opengl

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// withContext makes a 3.3 core context on a hidden window, through
// wglCreateContextAttribsARB, and resolves the package against it with
// DefaultProcAddress: wglGetProcAddress, then opengl32.dll's exports.
func withContext(t *testing.T, f func()) {
	t.Helper()
	proc := func(dll, name string) uintptr {
		h, err := syscall.LoadLibrary(dll)
		if err != nil {
			t.Skipf("%s: %v", dll, err)
		}
		p, err := syscall.GetProcAddress(h, name)
		if err != nil {
			t.Skipf("%s: %v", name, err)
		}
		return p
	}
	call := func(fn uintptr, args ...uintptr) uintptr {
		r, _, _ := syscall.SyscallN(fn, args...)
		return r
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	class, _ := syscall.UTF16PtrFromString("opengl-test")
	wc := struct {
		size, style                   uint32
		wndProc                       uintptr
		clsExtra, wndExtra            int32
		instance, icon, cursor, brush uintptr
		menuName, className           *uint16
		iconSm                        uintptr
	}{wndProc: proc("user32.dll", "DefWindowProcW"), className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	call(proc("user32.dll", "RegisterClassExW"), uintptr(unsafe.Pointer(&wc)))
	hwnd := call(proc("user32.dll", "CreateWindowExW"), 0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 16, 16, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Skip("CreateWindowExW failed")
	}
	defer call(proc("user32.dll", "DestroyWindow"), hwnd)
	dc := call(proc("user32.dll", "GetDC"), hwnd)

	var pfd [40]byte // PIXELFORMATDESCRIPTOR
	*(*uint16)(unsafe.Pointer(&pfd[0])) = 40
	*(*uint16)(unsafe.Pointer(&pfd[2])) = 1
	*(*uint32)(unsafe.Pointer(&pfd[4])) = 0x4 | 0x20 | 0x1 // PFD_DRAW_TO_WINDOW, PFD_SUPPORT_OPENGL, PFD_DOUBLEBUFFER
	pfd[9] = 32                                            // cColorBits
	pfd[23] = 24                                           // cDepthBits
	format := call(proc("gdi32.dll", "ChoosePixelFormat"), dc, uintptr(unsafe.Pointer(&pfd[0])))
	if format == 0 || call(proc("gdi32.dll", "SetPixelFormat"), dc, format, uintptr(unsafe.Pointer(&pfd[0])))&0xffffffff == 0 {
		t.Skip("no OpenGL pixel format")
	}
	// A format is either GDI's own GL 1.1, PFD_GENERIC_FORMAT without
	// PFD_GENERIC_ACCELERATED, or the installed driver's; which one decides
	// who makes the context, so say which was chosen.
	describe := proc("gdi32.dll", "DescribePixelFormat")
	flags := func(i uintptr) uint32 {
		var d [40]byte
		call(describe, dc, i, 40, uintptr(unsafe.Pointer(&d[0])))
		return *(*uint32)(unsafe.Pointer(&d[4]))
	}
	generic := func(f uint32) bool { return f&0x40 != 0 && f&0x1000 == 0 }
	n, gdi := call(describe, dc, 1, 0, 0), 0
	for i := uintptr(1); i <= n; i++ {
		if generic(flags(i)) {
			gdi++
		}
	}
	t.Logf("pixel format %d of %d, flags %#x, generic %v; %d of the %d are GDI's", format, n, flags(format), generic(flags(format)), gdi, n)
	makeCurrent, deleteContext := proc("opengl32.dll", "wglMakeCurrent"), proc("opengl32.dll", "wglDeleteContext")
	legacy, _, err := syscall.SyscallN(proc("opengl32.dll", "wglCreateContext"), dc)
	if legacy == 0 {
		t.Skipf("wglCreateContext failed: %v (%d)", err, err)
	}
	defer call(deleteContext, legacy)
	call(makeCurrent, dc, legacy)
	createAttribs := DefaultProcAddress("wglCreateContextAttribsARB")
	if createAttribs == 0 {
		t.Skip("no wglCreateContextAttribsARB")
	}
	attrs := [...]int32{0x2091, 3, 0x2092, 3, 0x9126, 1, 0} // 3.3, WGL_CONTEXT_CORE_PROFILE_BIT_ARB
	ctx := call(createAttribs, dc, 0, uintptr(unsafe.Pointer(&attrs[0])))
	if ctx == 0 {
		t.Skip("no 3.3 core context")
	}
	defer call(deleteContext, ctx)
	call(makeCurrent, dc, ctx)
	defer call(makeCurrent, 0, 0)
	Init(DefaultProcAddress)
	f()
}
