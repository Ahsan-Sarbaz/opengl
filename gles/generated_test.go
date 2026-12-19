package gles

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Ahsan-Sarbaz/opengl/internal/binding"
)

func TestSpreadOfCommandsExists(t *testing.T) {
	for _, c := range []struct {
		fn  string
		ver float64
	}{
		{"DrawArrays", 2.0}, {"CreateShader", 2.0}, {"GenVertexArrays", 3.0}, {"BlitFramebuffer", 3.0},
		{"TexStorage3D", 3.0}, {"DispatchCompute", 3.1}, {"ProgramUniform1i", 3.1},
		{"DebugMessageCallback", 3.2}, {"PrimitiveBoundingBox", 3.2}, {"TexBuffer", 3.2},
	} {
		if !hasFunc(t, c.fn) {
			t.Errorf("%s (ES %g) is missing from the binding", c.fn, c.ver)
		}
		if got := procVersion(t, "gl"+c.fn); got != c.ver {
			t.Errorf("gl%s is recorded as ES %g, want %g", c.fn, got, c.ver)
		}
	}
	// ES extensions, including the halves of shared ones that are ES only.
	for _, fn := range []string{"ActiveShaderProgramEXT", "DebugMessageCallbackKHR", "EGLImageTargetTexture2DOES", "BindVertexArrayOES", "DrawElementsBaseVertexEXT"} {
		if !hasFunc(t, fn) {
			t.Errorf("%s is missing from the binding", fn)
		}
	}
}

// Desktop GL that OpenGL ES never had.
func TestNoDesktopOnlyCommands(t *testing.T) {
	for _, fn := range []string{"GetTexImage", "DrawBuffer", "ActiveProgramEXT", "DebugMessageCallbackARB", "ClipControl", "VertexAttribLPointer", "VertexAttribLPointerWithOffset"} {
		if hasFunc(t, fn) {
			t.Errorf("%s is desktop GL only", fn)
		}
	}
}

func TestEnumValues(t *testing.T) {
	if ACTIVE_PROGRAM_EXT != 0x8259 {
		t.Errorf("ACTIVE_PROGRAM_EXT = %#x, want ES's 0x8259, not GL's 0x8B8D", ACTIVE_PROGRAM_EXT)
	}
	if uint64(TIMEOUT_IGNORED) != 0xFFFFFFFFFFFFFFFF {
		t.Error("TIMEOUT_IGNORED lost its width")
	}
}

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

func hasFunc(t *testing.T, name string) bool {
	t.Helper()
	b, err := os.ReadFile("commands.go")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(b), "\nfunc "+name+"(")
}
