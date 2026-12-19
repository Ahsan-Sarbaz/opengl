//go:build !windows

package ccall

import (
	"math"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// libc is where these find a C function to call. Any exported symbol with a
// known answer would do; strlen is the one every platform has.
func libc() string {
	switch runtime.GOOS {
	case "darwin":
		return "/usr/lib/libSystem.B.dylib"
	case "linux":
		return "libc.so.6"
	case "freebsd", "netbsd":
		return "libc.so"
	}
	return ""
}

// libm is where the float functions are: libSystem on darwin, its own library elsewhere.
func libm() string {
	switch runtime.GOOS {
	case "darwin":
		return libc()
	case "linux":
		return "libm.so.6"
	case "freebsd", "netbsd":
		return "libm.so"
	}
	return ""
}

func sym(t testing.TB, name string) uintptr { t.Helper(); return symIn(t, libc(), name) }

func symIn(t testing.TB, lib, name string) uintptr {
	t.Helper()
	if lib == "" {
		t.Skipf("no libc path known for %s", runtime.GOOS)
	}
	h, err := purego.Dlopen(lib, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil || h == 0 {
		t.Skipf("cannot open %s: %v", lib, err)
	}
	p, err := purego.Dlsym(h, name)
	if err != nil || p == 0 {
		t.Skipf("cannot resolve %s: %v", name, err)
	}
	return p
}

//go:linkname pooledSyscallN github.com/ebitengine/purego.syscall_SyscallN
//go:noescape
func pooledSyscallN(fn uintptr, ints, floats []uintptr, r8 uintptr) *syscallArgs

//go:linkname pooledArgs github.com/ebitengine/purego.thePool
var pooledArgs sync.Pool

// pooledType is purego's own type word for its block: the pool asserts it on
// Get, so a block goes back as purego's type, not this package's twin.
var pooledType = func() unsafe.Pointer {
	v := pooledArgs.Get()
	pooledArgs.Put(v)
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&v))[0]
}()

func callPooled(fn, a1 uintptr) uintptr {
	var ints [32]uintptr
	ints[0] = a1
	s := pooledSyscallN(fn, ints[:], ints[:8], 0)
	r := s.a1
	var v any
	*(*[2]unsafe.Pointer)(unsafe.Pointer(&v)) = [2]unsafe.Pointer{pooledType, unsafe.Pointer(s)}
	pooledArgs.Put(v)
	return r
}

// The generated bindings call CallN rather than purego.SyscallN, which is a
// linkname into purego's internals. This is what says the two still agree: an
// upgrade that renames or reshapes syscall_SyscallN fails here rather than in
// a renderer.
func TestRawCallMatchesSyscallN(t *testing.T) {
	fn := sym(t, "strlen")
	for _, s := range []string{"", "a", "ccall", "a rather longer string than the others"} {
		b := append([]byte(s), 0)
		arg := uintptr(unsafe.Pointer(&b[0]))
		want := uintptr(len(s))

		got, _, _ := purego.SyscallN(fn, arg)
		if got != want {
			t.Errorf("SyscallN(%q) = %d, want %d", s, got, want)
		}
		if got := callPooled(fn, arg); got != want {
			t.Errorf("pooled(%q) = %d, want %d", s, got, want)
		}
		if got := new(Frame).Call1(fn, arg); got != want {
			t.Errorf("Frame.Call1(%q) = %d, want %d", s, got, want)
		}
		runtime.KeepAlive(b)
	}
}

// The trampoline writes its float results to f1..f4 and reads a16..a32, so a
// block shorter than purego's own has it writing past the end of the caller's
// frame. strlen never notices; a double result in the wrong slot does, and so
// does the tail.
func TestArgsBlockMatchesPuregoLayout(t *testing.T) {
	fn := sym(t, "atof")
	b := []byte("2.5\x00")
	var g struct {
		args syscallArgs
		tail [16]uintptr
	}
	g.args = syscallArgs{fn: fn, a1: uintptr(unsafe.Pointer(&b[0]))}
	cgocall(fnPtr(syscallXABI0), unsafe.Pointer(&g.args))
	runtime.KeepAlive(b)
	if got := math.Float64frombits(uint64(g.args.floats[0])); got != 2.5 {
		t.Errorf("atof result in f1 = %v, want 2.5", got)
	}
	for i, w := range g.tail {
		if w != 0 {
			t.Fatalf("trampoline wrote %#x past the block, at word %d", w, i)
		}
	}
}

// Floats go to CallN in C order with Kinds marking them, and land where each
// ABI wants them: ldexp(x, e) takes x in the first float register and e in the
// first integer one, and jn(n, x) the other way round.
func TestFloatArgsReachC(t *testing.T) {
	lib := libm()
	ldexp, ldexpf := symIn(t, lib, "ldexp"), symIn(t, lib, "ldexpf")
	fmaf, pow, jn, j1 := symIn(t, lib, "fmaf"), symIn(t, lib, "pow"), symIn(t, lib, "jn"), symIn(t, lib, "j1")

	f := &Frame{Kinds: Float64}
	f.Call2(ldexp, F64(1.5), 3)
	if got := f.Float64Result(); got != 12 {
		t.Errorf("ldexp(1.5, 3) = %v, want 12", got)
	}
	f = &Frame{Kinds: Float32}
	f.Call2(ldexpf, F32(-0.75), 4)
	if got := f.Float32Result(); got != -12 {
		t.Errorf("ldexpf(-0.75, 4) = %v, want -12", got)
	}
	f = &Frame{Kinds: Float32 | Float32<<4 | Float32<<8}
	f.Call3(fmaf, F32(1.5), F32(2), F32(0.25))
	if got := f.Float32Result(); got != 3.25 {
		t.Errorf("fmaf(1.5, 2, 0.25) = %v, want 3.25", got)
	}
	f = &Frame{Kinds: Float64 | Float64<<4}
	f.Call2(pow, F64(3), F64(2))
	if got := f.Float64Result(); got != 9 {
		t.Errorf("pow(3, 2) = %v, want 9", got)
	}
	f = &Frame{Kinds: Float64}
	f.Call1(j1, F64(2.5))
	want := f.Float64Result()
	f = &Frame{Kinds: Float64 << 4}
	f.Call2(jn, 1, F64(2.5))
	if got := f.Float64Result(); got != want || want == 0 {
		t.Errorf("jn(1, 2.5) = %v, want j1(2.5) = %v", got, want)
	}
}

// place on its own, against the layouts the ABIs document, so the compaction
// is checked on every platform and the packing wherever it applies.
func TestPlace(t *testing.T) {
	var f Frame
	// f(int, float, int, double, int)
	f.Kinds = Float32<<4 | Float64<<12
	f.a1, f.a2, f.a3, f.a4, f.a5 = 1, F32(2), 3, F64(4), 5
	f.place(5)
	if f.a1 != 1 || f.a2 != 3 || f.a3 != 5 || f.floats[0] != F32(2) || f.floats[1] != F64(4) {
		t.Errorf("mixed: ints %d %d %d, floats %#x %#x", f.a1, f.a2, f.a3, f.floats[0], f.floats[1])
	}

	// Eight integers fill the registers on arm64 and overflow them on amd64;
	// then a uint32, a uint32, a pointer, a uint16, a byte and a uint64.
	f = Frame{Kinds: Int32<<32 | Int32<<36 | Int16<<44 | Int8<<48}
	in := [...]uintptr{1, 2, 3, 4, 5, 6, 7, 8, 0x11111111, 0x22222222, 0x3333333333333333, 0x4444, 0x55, 0x6666666666666666}
	copy((*[15]uintptr)(unsafe.Pointer(&f.a1))[:], in[:])
	f.place(len(in))
	var want []stackArg
	switch {
	case packedStack:
		// Apple: each at its own size and alignment.
		want = []stackArg{{0, 4, 0x11111111}, {4, 4, 0x22222222}, {8, 8, 0x3333333333333333}, {16, 2, 0x4444}, {18, 1, 0x55}, {24, 8, 0x6666666666666666}}
	case intRegs == 6:
		// System V: one 8-byte slot each, from the seventh.
		want = []stackArg{{0, 8, 7}, {8, 8, 8}, {16, 4, 0x11111111}, {24, 4, 0x22222222}, {32, 8, 0x3333333333333333}, {40, 2, 0x4444}, {48, 1, 0x55}, {56, 8, 0x6666666666666666}}
	default:
		want = []stackArg{{0, 4, 0x11111111}, {8, 4, 0x22222222}, {16, 8, 0x3333333333333333}, {24, 2, 0x4444}, {32, 1, 0x55}, {40, 8, 0x6666666666666666}}
	}
	checkStack(t, "integers", &f, want)
	for i := range intRegs {
		if got := (*[15]uintptr)(unsafe.Pointer(&f.a1))[i]; got != in[i] {
			t.Errorf("register argument %d moved: %d", i+1, got)
		}
	}

	// glDrawVkImageNV's shape: a uint64, a uint32, then nine floats, so the
	// ninth float is the first stack argument.
	f = Frame{}
	args := []uintptr{0xabcdef, 7}
	for i := range 9 {
		f.Kinds |= Float32 << (4 * (i + 2))
		args = append(args, F32(float32(i)+0.5))
	}
	copy((*[15]uintptr)(unsafe.Pointer(&f.a1))[:], args)
	f.place(len(args))
	if f.a1 != 0xabcdef || f.a2 != 7 {
		t.Errorf("stack float: ints %#x %d", f.a1, f.a2)
	}
	for i := range 8 {
		if f.floats[i] != F32(float32(i)+0.5) {
			t.Errorf("stack float: f%d = %#x, want %#x", i+1, f.floats[i], F32(float32(i)+0.5))
		}
	}
	checkStack(t, "floats", &f, []stackArg{{0, 4, uint64(F32(8.5))}})
}

type stackArg struct {
	off, size int
	want      uint64
}

// checkStack reads the stack arguments the trampoline will push, from the slot
// after the last integer register.
func checkStack(t *testing.T, what string, f *Frame, want []stackArg) {
	t.Helper()
	stack := unsafe.Slice((*byte)(unsafe.Pointer(&(*[32]uintptr)(unsafe.Pointer(&f.a1))[intRegs])), 64)
	for _, w := range want {
		var v uint64
		for i := w.size - 1; i >= 0; i-- {
			v = v<<8 | uint64(stack[w.off+i])
		}
		if v != w.want {
			t.Errorf("%s: stack argument at +%d: %#x, want %#x", what, w.off, v, w.want)
		}
	}
}

//go:noinline
func memsetAtDepth(fn uintptr, depth int) uint64 {
	if depth > 0 {
		return memsetAtDepth(fn, depth-1)
	}
	var out uint64
	new(Frame).Call3(fn, uintptr(unsafe.Pointer(&out)), 0xab, 8)
	return out
}

// The bindings' out-parameter shape: a stack cell whose address is already a
// uintptr when CallN starts. Sweeping the depth puts CallN's frame across a
// stack-growth boundary; C must still write the cell the caller reads.
func TestOutCellSurvivesStackGrowth(t *testing.T) {
	fn := sym(t, "memset")
	done := make(chan uint64)
	for d := range 2000 {
		go func() { done <- memsetAtDepth(fn, d) }()
		if got := <-done; got != 0xabababababababab {
			t.Fatalf("depth %d: out cell = %#x after the call, want 0xabab...", d, got)
		}
	}
}

// The whole reason CallN exists: purego.SyscallN is variadic and carries
// go:uintptrescapes, so its argument slice escapes and every call with an
// argument allocates. A renderer makes thousands of calls a frame and a
// renderer's steady state is zero allocations.
func TestRawCallDoesNotAllocate(t *testing.T) {
	fn := sym(t, "strlen")
	b := []byte("ccall\x00")
	arg := uintptr(unsafe.Pointer(&b[0]))

	if n := testing.AllocsPerRun(1000, func() { new(Frame).Call1(fn, arg) }); n != 0 {
		t.Errorf("Frame.Call1 allocates %v per call, want 0", n)
	}
	ldexp := symIn(t, libm(), "ldexp")
	float := func() {
		f := &Frame{Kinds: Float64}
		f.Call2(ldexp, F64(1.5), 3)
		_ = f.Float64Result()
	}
	if n := testing.AllocsPerRun(1000, float); n != 0 {
		t.Errorf("a float call allocates %v per call, want 0", n)
	}
	if n := testing.AllocsPerRun(1000, func() { purego.SyscallN(fn, arg) }); n == 0 {
		t.Log("purego.SyscallN no longer allocates; this package could be dropped")
	}
}

func benchVariant(b *testing.B, call func(fn, arg uintptr) uintptr) {
	fn := sym(b, "strlen")
	buf := []byte("ccall\x00")
	arg := uintptr(unsafe.Pointer(&buf[0]))
	b.ReportAllocs()
	for b.Loop() {
		call(fn, arg)
	}
	runtime.KeepAlive(buf)
}

func BenchmarkCallSyscallN(b *testing.B) {
	benchVariant(b, func(fn, arg uintptr) uintptr { r, _, _ := purego.SyscallN(fn, arg); return r })
}
func BenchmarkCallPooled(b *testing.B) { benchVariant(b, callPooled) }
func BenchmarkCallStack(b *testing.B) {
	benchVariant(b, func(fn, arg uintptr) uintptr { return new(Frame).Call1(fn, arg) })
}
