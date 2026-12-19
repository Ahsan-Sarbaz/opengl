package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

var (
	regOnce sync.Once
	reg     *registry
	regErr  error
)

func testRegistry(t *testing.T) *registry {
	t.Helper()
	regOnce.Do(func() { reg, regErr = loadRegistry("gl.xml") })
	if regErr != nil {
		t.Fatal(regErr)
	}
	return reg
}

// go generate ./... reproduces the checked-in bindings byte for byte.
func TestGeneratedIsCurrent(t *testing.T) {
	for _, c := range []struct {
		dir, pkg, api, version, profile string
		ver                             float64
	}{
		{"../../..", "opengl", "gl", "4.6", "core", 4.6},
		{"../../../gles", "gles", "gles2", "3.2", "", 3.2},
	} {
		g, err := generate(testRegistry(t), c.pkg, c.api, c.version, c.ver, c.profile, true)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range g.files {
			got, err := os.ReadFile(filepath.Join(c.dir, name))
			switch {
			case want == nil && !os.IsNotExist(err):
				t.Errorf("%s/%s exists, and the generator does not write it", c.pkg, name)
			case want != nil && err != nil:
				t.Errorf("%s/%s: %v", c.pkg, name, err)
			case want != nil && !bytes.Equal(got, want) && bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want):
				t.Errorf("%s/%s has CRLF line endings where the generator writes LF; check it out as .gitattributes says", c.pkg, name)
			case want != nil && !bytes.Equal(got, want):
				t.Errorf("%s/%s is not what the generator writes; run go generate ./...", c.pkg, name)
			}
		}
		if len(g.skipped) > 0 {
			t.Errorf("%s left out %v", c.pkg, g.skipped)
		}
	}
}

func TestGoType(t *testing.T) {
	for c, want := range map[string]string{
		"GLenum":                   "uint32",
		"GLboolean":                "bool",
		"GLboolean *":              "*bool",
		"const GLchar *":           "*uint8",
		"const GLchar *const*":     "**uint8",
		"GLsizeiptr":               "int",
		"GLintptr":                 "int",
		"const GLintptr *":         "*int",
		"GLint64":                  "int64",
		"GLuint64EXT *":            "*uint64",
		"GLhalfNV":                 "uint16",
		"GLsync":                   "uintptr",
		"GLhandleARB":              "HandleARB",
		"GLhandleARB *":            "*HandleARB",
		"GLeglImageOES":            "unsafe.Pointer",
		"void *":                   "unsafe.Pointer",
		"const void *const*":       "*unsafe.Pointer",
		"void **":                  "*unsafe.Pointer",
		"struct _cl_context *":     "unsafe.Pointer",
		"struct _cl_event *":       "unsafe.Pointer",
		"GLDEBUGPROC":              "DebugProc",
		"GLDEBUGPROCAMD":           "DebugProcAMD",
		"GLVULKANPROCNV":           "unsafe.Pointer",
		"GLvdpauSurfaceNV":         "int",
		"const GLvdpauSurfaceNV *": "*int",
		"void":                     "",
	} {
		got, err := goType(c)
		if err != nil || got != want {
			t.Errorf("goType(%q) = %q, %v; want %q", c, got, err, want)
		}
	}
	for _, c := range []string{"GLfoo", "struct _cl_context", "GLDEBUGPROC *"} {
		if got, err := goType(c); err == nil {
			t.Errorf("goType(%q) = %q, want an error", c, got)
		}
	}
}

// Every C type a GL or GLES command takes or returns maps, so a registry
// update that adds one fails here rather than in generation.
func TestEveryTypeMaps(t *testing.T) {
	for _, c := range testRegistry(t).Commands.Command {
		for _, s := range append([]sig{c.Proto}, c.Param...) {
			if _, err := goType(s.ctype); err != nil {
				t.Errorf("%s: %v", c.Proto.name, err)
			}
		}
	}
}

func TestParamNames(t *testing.T) {
	for in, want := range map[string]string{
		"type": "xtype", "string": "xstring", "func": "xfunc", "range": "xrange", "map": "xmap",
		"len": "xlen", "cap": "xcap", "fr": "xfr", "r1": "xr1", "c3": "xc3", "runtime": "xruntime",
		"unsafe": "xunsafe", "ptr": "ptr", "pointer": "pointer", "x": "x",
	} {
		if got := paramName(in); got != want {
			t.Errorf("paramName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKinds(t *testing.T) {
	ints := func(types ...string) fn {
		var f fn
		for i, ty := range types {
			f.Params = append(f.Params, param{Name: string(rune('a' + i)), Type: ty})
		}
		return f
	}
	for _, c := range []struct {
		f    fn
		want string
	}{
		{ints("uint32", "int32"), ""},
		{ints("int32", "float32"), "ccall.Float32<<4"},
		{ints("float64", "float64"), "ccall.Float64 | ccall.Float64<<4"},
		// Integers past the eighth, if narrower than 8 bytes; floats do not
		// count towards the eight.
		{ints("uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "unsafe.Pointer"), "ccall.Int32<<32"},
		{ints("float32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint32", "uint16"), "ccall.Float32 | ccall.Int16<<36"},
		{ints("int", "int", "int", "int", "int", "int", "int", "int", "int", "uintptr"), ""},
		{ints("int", "int", "int", "int", "int", "int", "int", "int", "bool", "uint8"), "ccall.Int8<<32 | ccall.Int8<<36"},
	} {
		if got := c.f.kinds(); got != c.want {
			t.Errorf("kinds(%v) = %q, want %q", c.f.Params, got, c.want)
		}
	}
}

func TestResolve(t *testing.T) {
	r := testRegistry(t)
	gl, err := r.resolve("gl", 4.6, "core", true)
	if err != nil {
		t.Fatal(err)
	}
	es, err := r.resolve("gles2", 3.2, "", true)
	if err != nil {
		t.Fatal(err)
	}
	enum := func(fs *featureSet, name string) string {
		for _, e := range fs.enums {
			if e.Name == name {
				return e.Value
			}
		}
		return ""
	}
	if v := enum(gl, "GL_ACTIVE_PROGRAM_EXT"); v != "0x8B8D" {
		t.Errorf("gl GL_ACTIVE_PROGRAM_EXT = %s", v)
	}
	if v := enum(es, "GL_ACTIVE_PROGRAM_EXT"); v != "0x8259" {
		t.Errorf("gles2 GL_ACTIVE_PROGRAM_EXT = %s", v)
	}
	// Removed by 3.2 core and required again by 4.3: present, and from 4.3.
	for _, e := range gl.enums {
		if e.Name == "GL_STACK_OVERFLOW" && e.Origin != "GL 4.3" {
			t.Errorf("GL_STACK_OVERFLOW from %s, want GL 4.3", e.Origin)
		}
	}
	if gl.coreVersion["glDebugMessageCallback"] != 4.3 || !slices.Contains(gl.providers["glDebugMessageCallback"], "GL_KHR_debug") {
		t.Errorf("glDebugMessageCallback: version %v, providers %v", gl.coreVersion["glDebugMessageCallback"], gl.providers["glDebugMessageCallback"])
	}
	if _, ok := gl.origin["glDebugMessageCallbackKHR"]; ok {
		t.Error("gl has glDebugMessageCallbackKHR, which GL_KHR_debug requires for gles2 only")
	}
	if _, ok := es.origin["glDebugMessageCallbackKHR"]; !ok {
		t.Error("gles2 lacks glDebugMessageCallbackKHR")
	}
	// Removed by 3.2 core and core again from 4.3: introduced in 1.1, with a gap.
	if v, g := gl.coreVersion["glGetPointerv"], gl.gap["glGetPointerv"]; v != 1.1 || g != [2]float64{3.2, 4.3} {
		t.Errorf("glGetPointerv: version %v, gap %v", v, g)
	}
	// Providers include extensions the registry gives the compatibility
	// profile only, which a core context may still list.
	for cmd, ext := range map[string]string{"glEnableIndexedEXT": "GL_EXT_draw_buffers2", "glUniform1i64NV": "GL_AMD_gpu_shader_int64"} {
		if !slices.Contains(gl.providers[cmd], ext) {
			t.Errorf("%s providers %v lack %s", cmd, gl.providers[cmd], ext)
		}
	}
	if slices.Contains(gl.extensions, "GL_ARB_shader_objects") {
		t.Error("gl core has GL_ARB_shader_objects, which only the compatibility profile supports")
	}
	if slices.Contains(gl.extensions, "GL_OES_vertex_array_object") || !slices.Contains(es.extensions, "GL_OES_vertex_array_object") {
		t.Error("GL_OES_vertex_array_object is in the wrong API")
	}
}
