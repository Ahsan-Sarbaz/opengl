//go:build windows && amd64

package ccall

import (
	"math"
	"syscall"
)

// Frame is one C call's arguments, as frame.go's is elsewhere. Here the ABI is
// positional, so CallN passes them as they come and Kinds changes nothing; it
// is kept so the bindings read the same on every platform.
type Frame struct {
	Kinds uint64
	r2    uintptr // XMM0 after the call, which SyscallN returns as r2
}

// Float32Result and Float64Result read a float return after CallN.
func (f *Frame) Float32Result() float32 { return math.Float32frombits(uint32(f.r2)) }

func (f *Frame) Float64Result() float64 { return math.Float64frombits(uint64(f.r2)) }

// Call0..Call15 are nosplit for the reason frame.go gives; SyscallN is too.

//go:nosplit
func (f *Frame) Call0(fn uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call1(fn, a1 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call2(fn, a1, a2 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call3(fn, a1, a2, a3 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call4(fn, a1, a2, a3, a4 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call5(fn, a1, a2, a3, a4, a5 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call6(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call7(fn, a1, a2, a3, a4, a5, a6, a7 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call8(fn, a1, a2, a3, a4, a5, a6, a7, a8 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call9(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call10(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call11(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call12(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call13(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call14(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14)
	f.r2 = r2
	return r1
}

//go:nosplit
func (f *Frame) Call15(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 uintptr) uintptr {
	r1, r2, _ := syscall.SyscallN(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15)
	f.r2 = r2
	return r1
}
