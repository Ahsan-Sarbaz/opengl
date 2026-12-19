//go:build darwin || linux || windows

package opengl

import (
	"slices"
	"testing"
)

// A real context, so the binding is checked against a driver rather than a
// fake: Init's version and extension reading, a draw that goes through floats,
// a bool and a buffer offset, and the two calls whose stack arguments Apple's
// arm64 ABI packs. withContext comes from the platform's file.
func TestRealContext(t *testing.T) {
	saveTable(t)
	withContext(t, func() {
		v := ContextVersion()
		t.Logf("GL_VERSION %q, renderer %q, %d extensions", GoStr(GetString(VERSION)), GoStr(GetString(RENDERER)), countExtensions())
		if v < 3.3 {
			t.Fatalf("ContextVersion = %v, want at least 3.3", v)
		}
		// What the version promises is kept, unless the driver does not have
		// it under that name. Mesa has three GL 4.5 commands, glGetnTexImage,
		// glGetnCompressedTexImage and glGetnUniformdv, only under the
		// ARB_robustness names they came from. A loader that answers for any
		// name, as glXGetProcAddress does, hides that; wglGetProcAddress does
		// not. Anything else missing fails.
		for _, name := range MissingBelow(v) {
			switch {
			case DefaultProcAddress(name) != 0:
				t.Errorf("%s is GL %v and resolves, and Init did not keep it", name, procVersion(t, name))
			case DefaultProcAddress(name+"ARB") != 0:
				t.Logf("%s is GL %v, and this driver has it only as %sARB", name, procVersion(t, name), name)
			default:
				t.Errorf("%s is GL %v, and this GL %v driver has no %[1]s or %[1]sARB", name, procVersion(t, name), v)
			}
		}
		// What the version does not promise is kept only through an extension
		// the context lists, whatever the loader answered.
		for name, ext := range map[string]string{
			"glDispatchCompute":     "GL_ARB_compute_shader",  // 4.3
			"glTexStorage2D":        "GL_ARB_texture_storage", // 4.2, and listed on macOS
			"glSpecializeShaderARB": "GL_ARB_gl_spirv",        // that extension only
			"glClipControl":         "GL_ARB_clip_control",    // 4.5
		} {
			ver := procVersion(t, name)
			want := ver > 0 && ver <= v || HasExtension(ext)
			if got := Supported(name); got != want {
				t.Errorf("%s on a %v context, %s listed %v: Supported %v, want %v", name, v, ext, HasExtension(ext), got, want)
			}
		}
		// 4.6 alone, under its own name.
		if Supported("glSpecializeShader") != (v >= 4.6) {
			t.Errorf("glSpecializeShader on a %v context: Supported %v", v, Supported("glSpecializeShader"))
		}
		if v < 4.6 && len(MissingBelow(4.6)) == 0 {
			t.Errorf("MissingBelow(4.6) is empty on a %v context", v)
		}

		const w, h = 16, 16
		var fbo, rb, tex [2]uint32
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

		prog := program(t, `#version 410 core
layout(location = 0) in vec2 pos;
void main() { gl_Position = vec4(pos, 0, 1); }`, `#version 410 core
uniform vec4 color;
out vec4 frag;
void main() { frag = color; }`)
		UseProgram(prog)
		Uniform4f(GetUniformLocation(prog, Str("color\x00")), 1, 0, 0.5, 1)

		// A triangle over the left half: the right half keeps the clear.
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

		// glBlitFramebuffer's mask and filter are its ninth and tenth arguments,
		// two GLenums Apple's ABI packs into one stack slot. Blit the left half
		// of the first framebuffer over the right half of the second.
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
		if got := px[(h/2*w+2)*4:][:4]; !slices.Equal(got, []byte{0, 0, 0, 0}) {
			t.Errorf("pixel outside the blit %v, want zero", got)
		}

		// glTexSubImage3D's format and type are the ninth and tenth arguments
		// too, followed by the pixel pointer.
		GenTextures(1, &tex[0])
		BindTexture(TEXTURE_3D, tex[0])
		TexImage3D(TEXTURE_3D, 0, RGBA8, 2, 2, 2, 0, RGBA, UNSIGNED_BYTE, nil)
		sub := []byte{1, 2, 3, 4, 5, 6, 7, 8}
		TexSubImage3D(TEXTURE_3D, 0, 1, 0, 1, 1, 2, 1, RGBA, UNSIGNED_BYTE, Ptr(sub))
		got := make([]byte, 2*2*2*4)
		GetTexImage(TEXTURE_3D, 0, RGBA, UNSIGNED_BYTE, Ptr(got))
		want := make([]byte, len(got))
		copy(want[(4+1)*4:], sub[:4]) // z=1, y=0, x=1
		copy(want[(6+1)*4:], sub[4:]) // z=1, y=1, x=1
		if !slices.Equal(got, want) {
			t.Errorf("3D texture after TexSubImage3D\n got %v\nwant %v", got, want)
		}

		if e := GetError(); e != NO_ERROR {
			t.Errorf("GetError = %#x", e)
		}
	})
}

func countExtensions() int {
	var n int32
	GetIntegerv(NUM_EXTENSIONS, &n)
	return int(n)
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
