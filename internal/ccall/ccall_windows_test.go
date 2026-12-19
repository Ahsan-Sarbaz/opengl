package ccall

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func winSym(t *testing.T, dll, name string) uintptr {
	t.Helper()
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

func TestWindowsCalls(t *testing.T) {
	strlen := winSym(t, "msvcrt.dll", "strlen")
	b := []byte("ccall\x00")
	if got := new(Frame).Call1(strlen, uintptr(unsafe.Pointer(&b[0]))); got != 5 {
		t.Errorf("strlen = %d, want 5", got)
	}
	runtime.KeepAlive(b)

	// Positional: ldexp's double is the first argument and its int the second,
	// jn's the other way round, and each takes the register of its position.
	ldexp, jn, j1 := winSym(t, "msvcrt.dll", "ldexp"), winSym(t, "msvcrt.dll", "_jn"), winSym(t, "msvcrt.dll", "_j1")
	pow, fmaf := winSym(t, "msvcrt.dll", "pow"), winSym(t, "ucrtbase.dll", "fmaf")
	f := &Frame{Kinds: Float64}
	f.Call2(ldexp, F64(1.5), 3)
	if got := f.Float64Result(); got != 12 {
		t.Errorf("ldexp(1.5, 3) = %v, want 12", got)
	}
	f = &Frame{Kinds: Float64 | Float64<<4}
	f.Call2(pow, F64(3), F64(2))
	if got := f.Float64Result(); got != 9 {
		t.Errorf("pow(3, 2) = %v, want 9", got)
	}
	f = &Frame{Kinds: Float32 | Float32<<4 | Float32<<8}
	f.Call3(fmaf, F32(1.5), F32(2), F32(0.25))
	if got := f.Float32Result(); got != 3.25 {
		t.Errorf("fmaf(1.5, 2, 0.25) = %v, want 3.25", got)
	}
	f = &Frame{Kinds: Float64}
	f.Call1(j1, F64(2.5))
	want := f.Float64Result()
	f = &Frame{Kinds: Float64 << 4}
	f.Call2(jn, 1, F64(2.5))
	if got := f.Float64Result(); got != want || want == 0 {
		t.Errorf("_jn(1, 2.5) = %v, want _j1(2.5) = %v", got, want)
	}

	if n := testing.AllocsPerRun(1000, func() {
		new(Frame).Call1(strlen, uintptr(unsafe.Pointer(&b[0])))
		f := &Frame{Kinds: Float64}
		f.Call2(ldexp, F64(1.5), 3)
	}); n != 0 {
		t.Errorf("%v allocations a call, want 0", n)
	}
}
