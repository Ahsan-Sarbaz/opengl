package opengl

import (
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/oozl-ui/ccall"
)

// saveTable puts every entry point and the last Init's state back when the
// test ends, so fakes do not leak into other tests.
func saveTable(t *testing.T) { t.Cleanup(table.Save()) }

// fakeContext is a context as Init sees it: a GL_VERSION, an extension list,
// and every entry point answering with an address that is never called.
//
// Its queries are Go callbacks, which the binding itself never uses: one runs
// on the calling goroutine's stack while C holds addresses on it, and growing
// or shrinking that stack moves them. So initFake runs them on a stack that does
// neither; see onHeldStack.
type fakeContext struct {
	version string
	exts    []string
	absent  []string // names the loader has no address for
	compat  bool     // GL_CONTEXT_PROFILE_MASK says compatibility
}

const fakeAddr = 0x1000

func (c *fakeContext) get() func(string) uintptr {
	version := append([]byte(c.version), 0)
	exts := make([][]byte, len(c.exts))
	for i, e := range c.exts {
		exts[i] = append([]byte(e), 0)
	}
	getString := ccall.NewCallback(func(name uintptr) uintptr {
		if uint32(name) == VERSION {
			return uintptr(unsafe.Pointer(&version[0]))
		}
		return 0
	})
	getIntegerv := ccall.NewCallback(func(pname uintptr, out *int32) uintptr {
		switch uint32(pname) {
		case NUM_EXTENSIONS:
			*out = int32(len(exts))
		case CONTEXT_PROFILE_MASK:
			*out = CONTEXT_CORE_PROFILE_BIT
			if c.compat {
				*out = CONTEXT_COMPATIBILITY_PROFILE_BIT
			}
		}
		return 0
	})
	getStringi := ccall.NewCallback(func(name, i uintptr) uintptr {
		return uintptr(unsafe.Pointer(&exts[i][0]))
	})
	return func(name string) uintptr {
		runtime.KeepAlive(version)
		switch {
		case slices.Contains(c.absent, name):
			return 0
		case name == "glGetString":
			return getString
		case name == "glGetIntegerv":
			return getIntegerv
		case name == "glGetStringi":
			return getStringi
		}
		return fakeAddr
	}
}

// initFake is Init against a fake context; see fakeContext.
func initFake(t *testing.T, c *fakeContext) []string {
	t.Helper()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	var missing []string
	onHeldStack(0, func() { missing = Init(c.get()) })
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
	saveTable(t)
	if Supported("glDrawArrays") {
		t.Error("glDrawArrays is supported before Init")
	}
	if Supported("glNoSuchCommand") {
		t.Error("an unknown name is supported")
	}
	err := MustSupport("glDrawArrays")
	if err == nil || !strings.Contains(err.Error(), "Init has not run") {
		t.Errorf("MustSupport before Init: %v", err)
	}
	// Nothing has resolved, so every 1.0 entry point is missing, not none.
	missing := MissingBelow(1.0)
	if !slices.Contains(missing, "glClear") || !slices.Contains(missing, "glViewport") {
		t.Errorf("MissingBelow(1.0) before Init = %v, want every 1.0 entry point", missing)
	}
	if ContextVersion() != 0 || HasExtension("GL_KHR_debug") {
		t.Error("a context version or extension before Init")
	}
}

// Init keeps what the context's version and extensions provide, whatever the
// loader answered: glXGetProcAddress answers for anything.
func TestInitKeepsWhatTheContextProvides(t *testing.T) {
	saveTable(t)
	ctx := &fakeContext{version: "3.3.0 NVIDIA 550.54", exts: []string{"GL_ARB_compute_shader"}, absent: []string{"glUniform1d"}}
	missing := initFake(t, ctx)
	if ContextVersion() != 3.3 {
		t.Fatalf("ContextVersion = %v, want 3.3", ContextVersion())
	}
	for name, want := range map[string]bool{
		"glDrawArrays":           true,  // 1.1
		"glVertexAttribDivisor":  true,  // 3.3
		"glDispatchCompute":      true,  // 4.3, and GL_ARB_compute_shader is listed
		"glTexStorage2D":         false, // 4.2, and GL_ARB_texture_storage is not
		"glDebugMessageCallback": false, // 4.3 or GL_KHR_debug
		"glUniform1d":            false, // 4.0, and absent anyway
	} {
		if got := Supported(name); got != want {
			t.Errorf("Supported(%s) = %v, want %v", name, got, want)
		}
		if got := !slices.Contains(missing, name); got != want {
			t.Errorf("%s in Init's missing list: %v, want %v", name, !got, !want)
		}
	}
	if pTexStorage2D != 0 {
		t.Error("an entry point the context lacks kept its address")
	}
	if m := MissingBelow(3.3); len(m) != 0 {
		t.Errorf("MissingBelow(3.3) = %v", m)
	}
	if m := MissingBelow(4.0); !slices.Contains(m, "glUniform1d") {
		t.Errorf("MissingBelow(4.0) = %v, want glUniform1d in it", m)
	}
	if !slices.IsSorted(missing) {
		t.Error("Init's missing list is not sorted")
	}
}

// A second Init, for a context recreated or another one made current,
// re-resolves everything: what the first kept and the second does not is gone.
func TestInitAgain(t *testing.T) {
	saveTable(t)
	initFake(t, &fakeContext{version: "4.6.0", exts: []string{"GL_KHR_debug"}})
	if !Supported("glDispatchCompute") || !Supported("glDebugMessageCallback") {
		t.Fatal("a 4.6 context lacks 4.3")
	}
	initFake(t, &fakeContext{version: "3.2.0"})
	if Supported("glDispatchCompute") || pDispatchCompute != 0 {
		t.Error("glDispatchCompute survived an Init against a 3.2 context")
	}
	if !Supported("glFenceSync") {
		t.Error("glFenceSync is 3.2 and did not resolve")
	}
	if ContextVersion() != 3.2 || HasExtension("GL_KHR_debug") {
		t.Errorf("second Init kept the first context's version or extensions")
	}
}

// glGetPointerv is 1.1, left out of the core profile from 3.2 until 4.3: kept
// on a 2.1 or 3.1 context and a 3.3 compatibility one, not on 3.3 core.
func TestCoreProfileGap(t *testing.T) {
	saveTable(t)
	for _, c := range []struct {
		ctx  fakeContext
		want bool
	}{
		{fakeContext{version: "2.1 Metal"}, true},
		{fakeContext{version: "3.3.0"}, false},
		{fakeContext{version: "3.3.0", compat: true}, true},
		{fakeContext{version: "3.1.0"}, true}, // the registry removes it from 3.2
		{fakeContext{version: "4.3.0"}, true},
	} {
		initFake(t, &c.ctx)
		if got := Supported("glGetPointerv"); got != c.want {
			t.Errorf("%+v: glGetPointerv %v, want %v", c.ctx, got, c.want)
		}
		if m := MissingBelow(ContextVersion()); slices.Contains(m, "glGetPointerv") && !c.want {
			t.Errorf("%+v: MissingBelow counts glGetPointerv, which this version's core profile lacks", c.ctx)
		}
	}
}

// A desktop binding asked to resolve against an OpenGL ES context keeps
// nothing core, since its version numbers do not mean that API's.
func TestInitOnTheOtherAPI(t *testing.T) {
	saveTable(t)
	initFake(t, &fakeContext{version: "OpenGL ES 3.2 Mesa 24.0"})
	if ContextVersion() != 0 || Supported("glDrawArrays") {
		t.Errorf("an ES context: version %v, glDrawArrays %v", ContextVersion(), Supported("glDrawArrays"))
	}
}

// No context current: GL_VERSION is NULL, and nothing is kept.
func TestInitWithoutAContext(t *testing.T) {
	saveTable(t)
	missing := initFake(t, &fakeContext{})
	if len(missing) != len(procs) {
		t.Errorf("%d of %d entry points kept with no context", len(procs)-len(missing), len(procs))
	}
}

func TestUnresolvedPanicsNamingIt(t *testing.T) {
	saveTable(t)
	pDrawArrays = 0
	defer func() {
		r, _ := recover().(string)
		if !strings.Contains(r, "glDrawArrays") {
			t.Errorf("panic %q does not name glDrawArrays", r)
		}
	}()
	DrawArrays(TRIANGLES, 0, 3)
}

// A call allocates nothing: integers, a float, a bool, a pointer and a slice
// through Ptr. Pointed at a real C function rather than a callback,
// whose own dispatch allocates.
func TestCallsDoNotAllocate(t *testing.T) {
	saveTable(t)
	noop := noopProc(t)
	pDrawArrays, pUniform4f, pClearColor, pVertexAttribPointer, pBufferData, pGetIntegerv, pTexSubImage3D, pGetString =
		noop, noop, noop, noop, noop, noop, noop, noop
	verts := make([]float32, 12)
	n := testing.AllocsPerRun(1000, func() {
		DrawArrays(TRIANGLES, 0, 3)
		Uniform4f(1, 0.5, 0.25, 0.125, 1)
		ClearColor(0, 0, 0, 1)
		VertexAttribPointerWithOffset(0, 2, FLOAT, true, 8, 16)
		BufferData(ARRAY_BUFFER, len(verts)*4, Ptr(verts), STATIC_DRAW)
		var v int32
		GetIntegerv(MAX_TEXTURE_SIZE, &v)
		TexSubImage3D(TEXTURE_3D, 0, 0, 0, 0, 1, 1, 1, RGBA, UNSIGNED_BYTE, Ptr(&v))
		_ = GetString(VERSION)
		_ = Str("color\x00")
	})
	if n != 0 {
		t.Errorf("%v allocations a run, want 0", n)
	}
}
