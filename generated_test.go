package opengl

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/oozl-ui/opengl/internal/binding"
)

// The binding is generated, so what a test can check is that the checked-in
// copy covers what the registry says. internal/cmd/glgen's own test checks
// that it is the copy the generator produces.

// A command the registry has must exist as a Go function. The list is spread
// across versions, because a bug in the feature resolution shows up as a whole
// version missing rather than as one name.
func TestSpreadOfCommandsExists(t *testing.T) {
	for _, c := range []struct {
		fn  string
		ver float64
	}{
		{"CullFace", 1.0}, {"DrawArrays", 1.1}, {"DrawRangeElements", 1.2},
		{"ActiveTexture", 1.3}, {"BlendFuncSeparate", 1.4}, {"GenBuffers", 1.5},
		{"CreateShader", 2.0}, {"UniformMatrix2x3fv", 2.1}, {"GenVertexArrays", 3.0},
		{"DrawArraysInstanced", 3.1}, {"FenceSync", 3.2}, {"VertexAttribDivisor", 3.3},
		{"BlendEquationi", 4.0}, {"ProgramUniform1i", 4.1}, {"TexStorage2D", 4.2},
		{"DispatchCompute", 4.3}, {"BufferStorage", 4.4}, {"ClipControl", 4.5},
		{"SpecializeShader", 4.6},
	} {
		if !hasFunc(t, c.fn) {
			t.Errorf("%s (GL %g) is missing from the binding", c.fn, c.ver)
		}
		if got := procVersion(t, "gl"+c.fn); got != c.ver {
			t.Errorf("gl%s is recorded as GL %g, want %g", c.fn, got, c.ver)
		}
	}
	// And the extensions, which arrive a different way.
	for _, fn := range []string{"DebugMessageCallbackARB", "GetTextureHandleARB", "DrawVkImageNV", "BufferPageCommitmentARB", "MultiDrawMeshTasksIndirectNV"} {
		if !hasFunc(t, fn) {
			t.Errorf("%s is missing from the binding", fn)
		}
	}
}

// The core profile removed the fixed-function pipeline, and a resolver that
// applied requires without removes would bring all of it back.
func TestCoreProfileRemovals(t *testing.T) {
	for _, fn := range []string{"Begin", "End", "Vertex3f", "MatrixMode", "LoadIdentity", "NewList", "Color3f", "ColorTable", "ClientActiveTexture"} {
		if hasFunc(t, fn) {
			t.Errorf("%s is compatibility-only and the core profile removed it", fn)
		}
	}
	src := read(t, "enums.go")
	for _, e := range []string{"\n\tQUAD_STRIP =", "\n\tMODELVIEW =", "\n\tCOMPILE =", "\n\tALPHA_TEST ="} {
		if strings.Contains(src, e) {
			t.Errorf("%q is a compatibility enum and the core profile removed it", strings.TrimSpace(e))
		}
	}
	// Enums the core profile removed in 3.2 and 4.3 required again.
	for _, e := range []string{"\n\tSTACK_OVERFLOW =", "\n\tSTACK_UNDERFLOW ="} {
		if !strings.Contains(src, e) {
			t.Errorf("%q is core again from 4.3 and is missing", strings.TrimSpace(e))
		}
	}
}

// GL_EXT_separate_shader_objects and GL_KHR_debug are supported by both APIs,
// but some of what they require is for OpenGL ES alone: no desktop driver has
// glActiveShaderProgramEXT or glDebugMessageCallbackKHR.
func TestNoESOnlyCommands(t *testing.T) {
	for _, fn := range []string{"ActiveShaderProgramEXT", "BindProgramPipelineEXT", "DebugMessageCallbackKHR", "PushDebugGroupKHR", "GetGraphicsResetStatusKHR", "ReadnPixelsKHR"} {
		if hasFunc(t, fn) {
			t.Errorf("%s is OpenGL ES only", fn)
		}
	}
	if hasFunc(t, "ActiveProgramEXT") == false {
		t.Error("glActiveProgramEXT, the desktop half of GL_EXT_separate_shader_objects, is missing")
	}
}

// An enum defined once per API with different values takes this API's, and
// one past 32 bits keeps all of them.
func TestEnumValues(t *testing.T) {
	if ACTIVE_PROGRAM_EXT != 0x8B8D {
		t.Errorf("ACTIVE_PROGRAM_EXT = %#x, want GL's 0x8B8D, not ES's 0x8259", ACTIVE_PROGRAM_EXT)
	}
	if uint64(TIMEOUT_IGNORED) != 0xFFFFFFFFFFFFFFFF || uint32(INVALID_INDEX) != 0xFFFFFFFF {
		t.Error("an enum lost its width")
	}
	if TEXTURE_2D != 0x0DE1 || DEBUG_OUTPUT != 0x92E0 {
		t.Error("an enum has the wrong value")
	}
}

// Every entry point is in the table exactly once, sorted, so Init resolves it
// and Supported can find it.
func TestEveryCommandIsBound(t *testing.T) {
	if len(procs) != CommandCount {
		t.Errorf("%d entry points in the table, but the package declares %d", len(procs), CommandCount)
	}
	if !slices.IsSortedFunc(procs[:], func(a, b binding.Proc) int { return strings.Compare(a.Name, b.Name) }) {
		t.Error("the table is not sorted by name")
	}
	for i := 1; i < len(procs); i++ {
		if procs[i].Name == procs[i-1].Name {
			t.Errorf("%s is in the table twice", procs[i].Name)
		}
	}
	for _, e := range procs {
		if e.Ver == 0 && len(e.Exts) == 0 {
			t.Errorf("%s has neither a version nor an extension, so Init can never keep it", e.Name)
		}
	}
}

// A float goes in a float register only if its wrapper says it is one, and a
// GLenum past the eighth integer argument is packed on Apple's arm64 only if
// its wrapper says how wide it is. Every wrapper whose result has at most 32
// bits says that too.
func TestKindsAreMarked(t *testing.T) {
	src := read(t, "commands.go")
	for fn, want := range map[string]string{
		"ClearColor":      "ccall.Float32 | ccall.Float32<<4 | ccall.Float32<<8 | ccall.Float32<<12",
		"DepthRange":      "ccall.Float64 | ccall.Float64<<4",
		"Uniform2f":       "ccall.Float32<<4 | ccall.Float32<<8",
		"TexSubImage3D":   "ccall.Int32<<32 | ccall.Int32<<36",
		"BlitFramebuffer": "ccall.Int32<<32 | ccall.Int32<<36",
	} {
		body := funcBody(t, src, fn)
		if !strings.Contains(body, "Kinds: "+want+" | ccall.Result32}") {
			t.Errorf("%s does not mark %s:\n%s", fn, want, body)
		}
	}
	for _, fn := range []string{"DrawArrays", "BindBuffer", "BufferSubData", "UniformMatrix4fv", "TexSubImage2D"} {
		if body := funcBody(t, src, fn); !strings.Contains(body, "Kinds: ccall.Result32}") {
			t.Errorf("%s takes no float and fits the registers, so only its result is to be marked:\n%s", fn, body)
		}
	}
	for _, fn := range []string{"MapBuffer", "GetString", "FenceSync", "GetTextureHandleARB"} {
		if body := funcBody(t, src, fn); strings.Contains(body, "Result32") {
			t.Errorf("%s has a result of 64 bits, but says it is 32:\n%s", fn, body)
		}
	}
}

// go-gl's types, where its generator's are right.
func TestGoGLTypes(t *testing.T) {
	src := read(t, "commands.go")
	for _, sig := range []string{
		"func BufferData(target uint32, size int, data unsafe.Pointer, usage uint32)",
		"func FenceSync(condition uint32, flags uint32) uintptr",
		"func GetString(name uint32) *uint8",
		"func ShaderSource(shader uint32, count int32, xstring **uint8, length *int32)",
		"func VertexAttribPointer(index uint32, size int32, xtype uint32, normalized bool, stride int32, pointer unsafe.Pointer)",
		"func CreateSyncFromCLeventARB(context unsafe.Pointer, event unsafe.Pointer, flags uint32) uintptr",
		"func GetVkProcAddrNV(name *uint8) unsafe.Pointer",
		"func DebugMessageCallback(callback DebugProc, userParam unsafe.Pointer)",
		"func GetTextureHandleARB(texture uint32) uint64",
		"func VertexAttribPointerWithOffset(index uint32, size int32, xtype uint32, normalized bool, stride int32, offset uintptr)",
		"func DrawElementsWithOffset(mode uint32, count int32, xtype uint32, indices uintptr)",
		"func GetVertexAttribPointerWithOffsetv(index uint32, pname uint32, offset **uintptr)",
	} {
		if !strings.Contains(src, "\n"+sig+" {") {
			t.Errorf("missing %s", sig)
		}
	}
}

func procVersion(t *testing.T, name string) float64 {
	t.Helper()
	for _, e := range procs {
		if e.Name == name {
			return e.Ver
		}
	}
	t.Fatalf("%s is not in the table", name)
	return 0
}

func funcBody(t *testing.T, src, name string) string {
	t.Helper()
	i := strings.Index(src, "\nfunc "+name+"(")
	if i < 0 {
		t.Fatalf("no func %s", name)
	}
	end := strings.Index(src[i:], "\n}\n")
	if end < 0 {
		t.Fatalf("func %s has no closing brace", name)
	}
	return src[i : i+end]
}

func hasFunc(t *testing.T, name string) bool {
	t.Helper()
	return strings.Contains(read(t, "commands.go"), "\nfunc "+name+"(")
}

var sources = map[string]string{}

func read(t *testing.T, name string) string {
	t.Helper()
	if s, ok := sources[name]; ok {
		return s
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	// The tests search the text by line, so the checkout's line endings do not
	// matter to them; glgen's TestGeneratedIsCurrent is the one that wants the
	// bytes exact.
	sources[name] = strings.ReplaceAll(string(b), "\r\n", "\n")
	return sources[name]
}
