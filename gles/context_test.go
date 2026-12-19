//go:build darwin || linux

package gles

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/ccall"
	"github.com/ebitengine/purego"
)

// libDirs are where to look for a libGLESv2 and a libEGL, GLES_DIR first: on
// Linux the system's, by name, and on a developer's Mac where ANGLE ships.
func libDirs() []string {
	home, _ := os.UserHomeDir()
	system := ""
	if runtime.GOOS == "linux" {
		system = "."
	}
	return []string{
		os.Getenv("GLES_DIR"),
		system,
		filepath.Join(home, "Library/Android/sdk/emulator/lib64/gles_angle"),
		"/Applications/Visual Studio Code.app/Contents/Frameworks/Electron Framework.framework/Versions/A/Libraries",
		"/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Libraries",
	}
}

// withContext makes an OpenGL ES 3 context on a pbuffer through EGL, with no
// window, and resolves this package against it.
func withContext(t *testing.T, f func()) {
	t.Helper()
	gl, el := "libGLESv2.dylib", "libEGL.dylib"
	if runtime.GOOS == "linux" {
		gl, el = "libGLESv2.so.2", "libEGL.so.1"
	}
	var gles, egl uintptr
	for _, d := range libDirs() {
		if d == "" {
			continue
		}
		if d != "." {
			gl, el = filepath.Join(d, filepath.Base(gl)), filepath.Join(d, filepath.Base(el))
		}
		g, err1 := purego.Dlopen(gl, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		e, err2 := purego.Dlopen(el, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err1 == nil && err2 == nil {
			gles, egl = g, e
			t.Logf("OpenGL ES from %s", d)
			break
		}
	}
	if gles == 0 {
		t.Skip("no libGLESv2 and libEGL found; set GLES_DIR to a directory holding both")
	}
	sym := func(h uintptr, name string) uintptr {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			t.Skipf("%s: %v", name, err)
		}
		return p
	}
	call := func(fn uintptr, args ...uintptr) uintptr {
		f := new(ccall.Frame)
		switch len(args) {
		case 0:
			return f.Call0(fn)
		case 1:
			return f.Call1(fn, args[0])
		case 2:
			return f.Call2(fn, args[0], args[1])
		case 3:
			return f.Call3(fn, args[0], args[1], args[2])
		case 4:
			return f.Call4(fn, args[0], args[1], args[2], args[3])
		}
		return f.Call5(fn, args[0], args[1], args[2], args[3], args[4])
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const (
		none, renderable, es3, surfaceType, pbuffer = 0x3038, 0x3040, 0x40, 0x3033, 0x1
		width, height, clientVersion, esAPI         = 0x3057, 0x3056, 0x3098, 0x30A0
	)
	dpy := call(sym(egl, "eglGetDisplay"), 0)
	if dpy == 0 || call(sym(egl, "eglInitialize"), dpy, 0, 0)&0xffffffff == 0 {
		t.Skip("eglInitialize failed")
	}
	defer call(sym(egl, "eglTerminate"), dpy)
	cfgAttrs := [...]int32{renderable, es3, surfaceType, pbuffer, none}
	var cfg uintptr
	var n int32
	if call(sym(egl, "eglChooseConfig"), dpy, uintptr(unsafe.Pointer(&cfgAttrs[0])), uintptr(unsafe.Pointer(&cfg)), 1, uintptr(unsafe.Pointer(&n)))&0xffffffff == 0 || n == 0 {
		t.Skip("no ES 3 pbuffer config")
	}
	surfAttrs := [...]int32{width, 16, height, 16, none}
	surf := call(sym(egl, "eglCreatePbufferSurface"), dpy, cfg, uintptr(unsafe.Pointer(&surfAttrs[0])))
	call(sym(egl, "eglBindAPI"), esAPI)
	ctxAttrs := [...]int32{clientVersion, 3, none}
	ctx := call(sym(egl, "eglCreateContext"), dpy, cfg, 0, uintptr(unsafe.Pointer(&ctxAttrs[0])))
	if surf == 0 || ctx == 0 {
		t.Skip("no ES 3 context")
	}
	defer call(sym(egl, "eglDestroyContext"), dpy, ctx)
	makeCurrent := sym(egl, "eglMakeCurrent")
	if call(makeCurrent, dpy, surf, surf, ctx)&0xffffffff == 0 {
		t.Skip("eglMakeCurrent failed")
	}
	defer call(makeCurrent, dpy, 0, 0, 0)

	if runtime.GOOS == "linux" {
		// The system's libraries, which DefaultProcAddress opens itself.
		Init(DefaultProcAddress)
		f()
		return
	}
	procAddr := sym(egl, "eglGetProcAddress")
	Init(func(name string) uintptr {
		if p, err := purego.Dlsym(gles, name); err == nil && p != 0 {
			return p
		}
		b := append([]byte(name), 0)
		p := new(ccall.Frame).Call1(procAddr, uintptr(unsafe.Pointer(&b[0])))
		runtime.KeepAlive(b)
		return p
	})
	f()
}

func TestRealContext(t *testing.T) {
	t.Cleanup(table.Save())
	withContext(t, func() {
		v := ContextVersion()
		t.Logf("GL_VERSION %q, renderer %q", GoStr(GetString(VERSION)), GoStr(GetString(RENDERER)))
		if v < 3 {
			t.Fatalf("ContextVersion = %v, want at least 3.0", v)
		}
		if missing := MissingBelow(v); len(missing) > 0 {
			t.Fatalf("MissingBelow(%v) = %v", v, missing)
		}
		if v < 3.2 && Supported("glDebugMessageCallback") {
			t.Error("an ES 3.2 entry point resolved on an older context")
		}

		const w, h = 16, 16
		var fbo, rb [2]uint32
		GenFramebuffers(2, &fbo[0])
		GenRenderbuffers(2, &rb[0])
		for i := range 2 {
			BindRenderbuffer(RENDERBUFFER, rb[i])
			RenderbufferStorage(RENDERBUFFER, RGBA8, w, h)
			BindFramebuffer(FRAMEBUFFER, fbo[i])
			FramebufferRenderbuffer(FRAMEBUFFER, COLOR_ATTACHMENT0, RENDERBUFFER, rb[i])
			if s := CheckFramebufferStatus(FRAMEBUFFER); s != FRAMEBUFFER_COMPLETE {
				t.Fatalf("framebuffer %d status %#x", i, s)
			}
		}
		BindFramebuffer(FRAMEBUFFER, fbo[0])
		Viewport(0, 0, w, h)
		ClearColor(0.25, 0.5, 0.75, 1)
		Clear(COLOR_BUFFER_BIT)

		prog := program(t, `#version 300 es
layout(location = 0) in vec2 pos;
void main() { gl_Position = vec4(pos, 0, 1); }`, `#version 300 es
precision mediump float;
uniform vec4 color;
out vec4 frag;
void main() { frag = color; }`)
		UseProgram(prog)
		Uniform4f(GetUniformLocation(prog, Str("color\x00")), 1, 0, 0.5, 1)
		verts := []float32{-1, -1, 0, -1, 0, 3, -1, 3}
		var vao, vbo uint32
		GenVertexArrays(1, &vao)
		BindVertexArray(vao)
		GenBuffers(1, &vbo)
		BindBuffer(ARRAY_BUFFER, vbo)
		BufferData(ARRAY_BUFFER, len(verts)*4, Ptr(verts), STATIC_DRAW)
		VertexAttribPointerWithOffset(0, 2, FLOAT, false, 8, 0)
		EnableVertexAttribArray(0)
		DrawArrays(TRIANGLE_FAN, 0, 4)

		px := readPixels(w, h)
		if got, want := px[(h/2*w+2)*4:][:4], []byte{255, 0, 128, 255}; !slices.Equal(got, want) {
			t.Errorf("drawn pixel %v, want %v", got, want)
		}
		if got, want := px[(h/2*w+w-2)*4:][:4], []byte{64, 128, 191, 255}; !slices.Equal(got, want) {
			t.Errorf("cleared pixel %v, want %v", got, want)
		}

		// The two calls whose ninth and tenth arguments Apple's arm64 ABI
		// packs into one stack slot.
		BindFramebuffer(FRAMEBUFFER, fbo[1])
		ClearColor(0, 0, 0, 0)
		Clear(COLOR_BUFFER_BIT)
		BindFramebuffer(READ_FRAMEBUFFER, fbo[0])
		BindFramebuffer(DRAW_FRAMEBUFFER, fbo[1])
		BlitFramebuffer(0, 0, w/2, h, w/2, 0, w, h, COLOR_BUFFER_BIT, NEAREST)
		BindFramebuffer(FRAMEBUFFER, fbo[1])
		px = readPixels(w, h)
		if got, want := px[(h/2*w+w-2)*4:][:4], []byte{255, 0, 128, 255}; !slices.Equal(got, want) {
			t.Errorf("blitted pixel %v, want %v", got, want)
		}

		var tex, fb3 uint32
		GenTextures(1, &tex)
		BindTexture(TEXTURE_3D, tex)
		TexImage3D(TEXTURE_3D, 0, RGBA8, 2, 2, 2, 0, RGBA, UNSIGNED_BYTE, nil)
		sub := []byte{1, 2, 3, 4, 5, 6, 7, 8}
		TexSubImage3D(TEXTURE_3D, 0, 1, 0, 1, 1, 2, 1, RGBA, UNSIGNED_BYTE, Ptr(sub))
		// ES has no GetTexImage: read layer 1 back through a framebuffer.
		GenFramebuffers(1, &fb3)
		BindFramebuffer(FRAMEBUFFER, fb3)
		FramebufferTextureLayer(FRAMEBUFFER, COLOR_ATTACHMENT0, tex, 0, 1)
		got := make([]byte, 2*2*4)
		ReadPixels(0, 0, 2, 2, RGBA, UNSIGNED_BYTE, Ptr(got))
		want := []byte{0, 0, 0, 0, 1, 2, 3, 4, 0, 0, 0, 0, 5, 6, 7, 8}
		if !slices.Equal(got, want) {
			t.Errorf("layer 1 after TexSubImage3D\n got %v\nwant %v", got, want)
		}
		if e := GetError(); e != NO_ERROR {
			t.Errorf("GetError = %#x", e)
		}
	})
}

// A debug message reaches the Go callback before the call that caused it
// returns, without GL calling Go.
func TestDebugOutput(t *testing.T) {
	t.Cleanup(table.Save())
	withContext(t, func() {
		setCallback, insert := DebugMessageCallback, DebugMessageInsert
		switch {
		case Supported("glDebugMessageCallback"):
		case Supported("glDebugMessageCallbackKHR"):
			setCallback, insert = DebugMessageCallbackKHR, DebugMessageInsertKHR
		default:
			t.Skip("no KHR_debug")
		}
		type msg struct {
			typ, severity uint32
			text          string
			user          unsafe.Pointer
		}
		var got []msg
		tag := new(int)
		Enable(DEBUG_OUTPUT)
		setCallback(func(source, gltype, id, severity uint32, length int32, message string, userParam unsafe.Pointer) {
			if int(length) != len(message) {
				t.Errorf("length %d for a message of %d bytes", length, len(message))
			}
			got = append(got, msg{gltype, severity, message, userParam})
			_ = GetError() // a GL call from inside the callback
		}, unsafe.Pointer(tag))
		t.Cleanup(func() { setCallback(nil, nil) })

		insert(DEBUG_SOURCE_APPLICATION, DEBUG_TYPE_MARKER, 7, DEBUG_SEVERITY_NOTIFICATION, -1, Str("hello\x00"))
		if len(got) != 1 || got[0].text != "hello" || got[0].typ != DEBUG_TYPE_MARKER || got[0].user != unsafe.Pointer(tag) {
			t.Fatalf("after DebugMessageInsert: %+v", got)
		}
		Enable(0xFFFF) // not an enum: GL_INVALID_ENUM, and a message saying so
		if len(got) < 2 || got[1].typ != DEBUG_TYPE_ERROR {
			t.Errorf("after an invalid Enable: %+v", got)
		}
		setCallback(nil, nil)
		n := len(got)
		insert(DEBUG_SOURCE_APPLICATION, DEBUG_TYPE_MARKER, 8, DEBUG_SEVERITY_NOTIFICATION, -1, Str("gone\x00"))
		if len(got) != n {
			t.Errorf("a message delivered after the callback was cleared: %+v", got[n:])
		}
	})
}

func readPixels(w, h int) []byte {
	px := make([]byte, w*h*4)
	ReadPixels(0, 0, int32(w), int32(h), RGBA, UNSIGNED_BYTE, Ptr(px))
	return px
}

func program(t *testing.T, vs, fs string) uint32 {
	t.Helper()
	p := CreateProgram()
	for _, s := range []struct {
		kind uint32
		src  string
	}{{VERTEX_SHADER, vs}, {FRAGMENT_SHADER, fs}} {
		sh := CreateShader(s.kind)
		src, free := Strs(s.src)
		ShaderSource(sh, 1, src, nil)
		free()
		CompileShader(sh)
		var ok int32
		GetShaderiv(sh, COMPILE_STATUS, &ok)
		if ok == 0 {
			log := make([]byte, 1024)
			GetShaderInfoLog(sh, int32(len(log)), nil, &log[0])
			t.Fatalf("compile: %s", GoStr(&log[0]))
		}
		AttachShader(p, sh)
	}
	LinkProgram(p)
	var ok int32
	GetProgramiv(p, LINK_STATUS, &ok)
	if ok == 0 {
		t.Fatal("link failed")
	}
	return p
}
