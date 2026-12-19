//go:build darwin

// The rows, each the same GL call made a different way:
//
//	ours                 this binding
//	go-gl                github.com/go-gl/gl/v4.1-core/gl, the cgo binding most Go code uses
//	cgo                  hand-written cgo with typed pointers: no runtime pointer check, the cgo floor
//	purego-SyscallN      purego's public variadic call
//	purego-RegisterFunc  purego's reflect-built typed function
//
// Each is used as its documentation says, so a row includes what it takes to
// hand it Go data: Ptr for go-gl, a typed function for RegisterFunc. Every row
// drives the same context, a CGL 4.1 core one with no window.
//
// Run from this directory:
//
//	go test -run '^$' -bench . -count 10
package benchmarks

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	gl "github.com/Ahsan-Sarbaz/opengl"
	"github.com/ebitengine/purego"
	gogl "github.com/go-gl/gl/v4.1-core/gl"
)

var (
	ctx, setCurrent uintptr

	// the context's objects
	program, vbo, tex uint32
	loc, mloc         int32

	// raw entry points for the cgo and purego rows
	fnBindBuffer, fnUniform4f, fnGetIntegerv, fnBufferSubData, fnUniformMatrix4fv, fnTexSubImage3D uintptr

	rfBindBuffer       func(target, buf uint32)
	rfUniform4f        func(loc int32, a, b, c, d float32)
	rfGetIntegerv      func(pname uint32, out *int32)
	rfBufferSubData    func(target uint32, off, size int, data unsafe.Pointer)
	rfUniformMatrix4fv func(loc, n int32, transpose bool, m *float32)
	rfTexSubImage3D    func(target uint32, level, x, y, z, w, h, d int32, format, typ uint32, px unsafe.Pointer)
	data               = make([]float32, 16)
	matrix             [16]float32
	pixel              = make([]byte, 4)
)

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	cgl := func(name string) uintptr {
		p := gl.DefaultProcAddress(name)
		if p == 0 {
			panic("no " + name)
		}
		return p
	}
	attrs := [...]int32{99, 0x4100, 0} // kCGLPFAOpenGLProfile, kCGLOGLPVersion_GL4_Core
	var pf uintptr
	var n int32
	if e, _, _ := purego.SyscallN(cgl("CGLChoosePixelFormat"), uintptr(unsafe.Pointer(&attrs[0])), uintptr(unsafe.Pointer(&pf)), uintptr(unsafe.Pointer(&n))); e != 0 {
		panic("CGLChoosePixelFormat")
	}
	if e, _, _ := purego.SyscallN(cgl("CGLCreateContext"), pf, 0, uintptr(unsafe.Pointer(&ctx))); e != 0 {
		panic("CGLCreateContext")
	}
	setCurrent = cgl("CGLSetCurrentContext")
	purego.SyscallN(setCurrent, ctx)

	gl.Init(gl.DefaultProcAddress)
	if missing := gl.MissingBelow(4.1); len(missing) > 0 {
		panic(missing)
	}
	if err := gogl.Init(); err != nil {
		panic(err)
	}
	setupObjects()

	fnBindBuffer = cgl("glBindBuffer")
	fnUniform4f = cgl("glUniform4f")
	fnGetIntegerv = cgl("glGetIntegerv")
	fnBufferSubData = cgl("glBufferSubData")
	fnUniformMatrix4fv = cgl("glUniformMatrix4fv")
	fnTexSubImage3D = cgl("glTexSubImage3D")
	purego.RegisterFunc(&rfBindBuffer, fnBindBuffer)
	purego.RegisterFunc(&rfUniform4f, fnUniform4f)
	purego.RegisterFunc(&rfGetIntegerv, fnGetIntegerv)
	purego.RegisterFunc(&rfBufferSubData, fnBufferSubData)
	purego.RegisterFunc(&rfUniformMatrix4fv, fnUniformMatrix4fv)
	purego.RegisterFunc(&rfTexSubImage3D, fnTexSubImage3D)
	os.Exit(m.Run())
}

// setupObjects makes the buffer, program and texture the calls work on, and
// leaves them bound.
func setupObjects() {
	gl.GenBuffers(1, &vbo)
	gl.BindBuffer(gl.ARRAY_BUFFER, vbo)
	gl.BufferData(gl.ARRAY_BUFFER, 256, nil, gl.DYNAMIC_DRAW)

	program = gl.CreateProgram()
	for _, s := range []struct {
		kind uint32
		src  string
	}{
		{gl.VERTEX_SHADER, "#version 410 core\nuniform mat4 m;\nvoid main() { gl_Position = m * vec4(0); }"},
		{gl.FRAGMENT_SHADER, "#version 410 core\nuniform vec4 color;\nout vec4 frag;\nvoid main() { frag = color; }"},
	} {
		sh := gl.CreateShader(s.kind)
		src, free := gl.Strs(s.src)
		gl.ShaderSource(sh, 1, src, nil)
		free()
		gl.CompileShader(sh)
		gl.AttachShader(program, sh)
	}
	gl.LinkProgram(program)
	gl.UseProgram(program)
	loc = gl.GetUniformLocation(program, gl.Str("color\x00"))
	mloc = gl.GetUniformLocation(program, gl.Str("m\x00"))
	if loc < 0 || mloc < 0 {
		panic("uniforms did not link")
	}

	gl.GenTextures(1, &tex)
	gl.BindTexture(gl.TEXTURE_3D, tex)
	gl.TexImage3D(gl.TEXTURE_3D, 0, gl.RGBA8, 4, 4, 4, 0, gl.RGBA, gl.UNSIGNED_BYTE, nil)
	if e := gl.GetError(); e != gl.NO_ERROR {
		panic(e)
	}
}

// bench runs body with the context current on the benchmark's own thread.
func bench(b *testing.B, body func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	purego.SyscallN(setCurrent, ctx)
	b.ReportAllocs()
	for b.Loop() {
		body()
	}
	if e := gl.GetError(); e != gl.NO_ERROR {
		b.Fatalf("GL error %#x", e)
	}
}

func BenchmarkBindBuffer(b *testing.B) {
	b.Run("ours", func(b *testing.B) { bench(b, func() { gl.BindBuffer(gl.ARRAY_BUFFER, vbo) }) })
	b.Run("go-gl", func(b *testing.B) { bench(b, func() { gogl.BindBuffer(gogl.ARRAY_BUFFER, vbo) }) })
	b.Run("cgo", func(b *testing.B) { bench(b, func() { cgoBindBuffer(fnBindBuffer, gl.ARRAY_BUFFER, vbo) }) })
	b.Run("purego-SyscallN", func(b *testing.B) {
		bench(b, func() { purego.SyscallN(fnBindBuffer, gl.ARRAY_BUFFER, uintptr(vbo)) })
	})
	b.Run("purego-RegisterFunc", func(b *testing.B) { bench(b, func() { rfBindBuffer(gl.ARRAY_BUFFER, vbo) }) })
}

// Four floats. SyscallN has no way to pass one.
func BenchmarkUniform4f(b *testing.B) {
	b.Run("ours", func(b *testing.B) { bench(b, func() { gl.Uniform4f(loc, 1, 0.5, 0.25, 1) }) })
	b.Run("go-gl", func(b *testing.B) { bench(b, func() { gogl.Uniform4f(loc, 1, 0.5, 0.25, 1) }) })
	b.Run("cgo", func(b *testing.B) { bench(b, func() { cgoUniform4f(fnUniform4f, loc, 1, 0.5, 0.25, 1) }) })
	b.Run("purego-RegisterFunc", func(b *testing.B) { bench(b, func() { rfUniform4f(loc, 1, 0.5, 0.25, 1) }) })
}

// An out-parameter on the caller's stack.
func BenchmarkGetIntegerv(b *testing.B) {
	b.Run("ours", func(b *testing.B) {
		bench(b, func() {
			var v int32
			gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &v)
		})
	})
	b.Run("go-gl", func(b *testing.B) {
		bench(b, func() {
			var v int32
			gogl.GetIntegerv(gogl.MAX_TEXTURE_SIZE, &v)
		})
	})
	b.Run("cgo", func(b *testing.B) {
		bench(b, func() {
			var v int32
			cgoGetIntegerv(fnGetIntegerv, gl.MAX_TEXTURE_SIZE, &v)
		})
	})
	b.Run("purego-SyscallN", func(b *testing.B) {
		bench(b, func() {
			var v int32
			purego.SyscallN(fnGetIntegerv, gl.MAX_TEXTURE_SIZE, uintptr(unsafe.Pointer(&v)))
		})
	})
	b.Run("purego-RegisterFunc", func(b *testing.B) {
		bench(b, func() {
			var v int32
			rfGetIntegerv(gl.MAX_TEXTURE_SIZE, &v)
		})
	})
}

// 64 bytes from a Go slice.
func BenchmarkBufferSubData(b *testing.B) {
	b.Run("ours", func(b *testing.B) { bench(b, func() { gl.BufferSubData(gl.ARRAY_BUFFER, 0, 64, gl.Ptr(data)) }) })
	b.Run("go-gl", func(b *testing.B) {
		bench(b, func() { gogl.BufferSubData(gogl.ARRAY_BUFFER, 0, 64, gogl.Ptr(data)) })
	})
	b.Run("cgo", func(b *testing.B) {
		bench(b, func() { cgoBufferSubData(fnBufferSubData, gl.ARRAY_BUFFER, 0, 64, &data[0]) })
	})
	b.Run("purego-SyscallN", func(b *testing.B) {
		bench(b, func() { purego.SyscallN(fnBufferSubData, gl.ARRAY_BUFFER, 0, 64, uintptr(unsafe.Pointer(&data[0]))) })
	})
	b.Run("purego-RegisterFunc", func(b *testing.B) {
		bench(b, func() { rfBufferSubData(gl.ARRAY_BUFFER, 0, 64, unsafe.Pointer(&data[0])) })
	})
}

// A bool and a pointer to a matrix.
func BenchmarkUniformMatrix4fv(b *testing.B) {
	b.Run("ours", func(b *testing.B) { bench(b, func() { gl.UniformMatrix4fv(mloc, 1, false, &matrix[0]) }) })
	b.Run("go-gl", func(b *testing.B) { bench(b, func() { gogl.UniformMatrix4fv(mloc, 1, false, &matrix[0]) }) })
	b.Run("cgo", func(b *testing.B) {
		bench(b, func() { cgoUniformMatrix4fv(fnUniformMatrix4fv, mloc, 1, false, &matrix[0]) })
	})
	b.Run("purego-SyscallN", func(b *testing.B) {
		bench(b, func() { purego.SyscallN(fnUniformMatrix4fv, uintptr(mloc), 1, 0, uintptr(unsafe.Pointer(&matrix[0]))) })
	})
	b.Run("purego-RegisterFunc", func(b *testing.B) {
		bench(b, func() { rfUniformMatrix4fv(mloc, 1, false, &matrix[0]) })
	})
}

// Eleven arguments, the ninth and tenth GLenums that Apple's arm64 ABI packs
// into one stack slot. SyscallN gives every stack argument a slot of its own,
// so on this machine it cannot make this call correctly.
func BenchmarkTexSubImage3D(b *testing.B) {
	b.Run("ours", func(b *testing.B) {
		bench(b, func() { gl.TexSubImage3D(gl.TEXTURE_3D, 0, 1, 1, 1, 1, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pixel)) })
	})
	b.Run("go-gl", func(b *testing.B) {
		bench(b, func() {
			gogl.TexSubImage3D(gogl.TEXTURE_3D, 0, 1, 1, 1, 1, 1, 1, gogl.RGBA, gogl.UNSIGNED_BYTE, gogl.Ptr(pixel))
		})
	})
	b.Run("cgo", func(b *testing.B) {
		bench(b, func() {
			cgoTexSubImage3D(fnTexSubImage3D, gl.TEXTURE_3D, 0, 1, 1, 1, 1, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, &pixel[0])
		})
	})
	b.Run("purego-RegisterFunc", func(b *testing.B) {
		bench(b, func() {
			rfTexSubImage3D(gl.TEXTURE_3D, 0, 1, 1, 1, 1, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, unsafe.Pointer(&pixel[0]))
		})
	})
}
