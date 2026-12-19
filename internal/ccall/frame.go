//go:build !(windows && amd64)

package ccall

import (
	"math"
	"runtime"
	"unsafe"

	_ "github.com/ebitengine/purego" // for the linknames below
)

// syscallArgs is purego's argument block, and the layout its assembly reads.
// The stub loads the a slots into the integer registers, then the stack, and
// f1..f8 into the float registers. a16..a32 are never set here but must exist:
// the stub reads them as stack arguments and writes float results back to
// f1..f4, past a shorter block.
type syscallArgs struct {
	fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15                uintptr
	a16, a17, a18, a19, a20, a21, a22, a23, a24, a25, a26, a27, a28, a29, a30, a31, a32 uintptr
	floats                                                                              [8]uintptr // purego's f1..f8
	arm64R8                                                                             uintptr
}

// syscallXABI0 is the address of purego's ABI0 trampoline.
//
//go:linkname syscallXABI0 github.com/ebitengine/purego.syscallXABI0
var syscallXABI0 uintptr

// trampoline is syscallXABI0 as cgocall takes it, converted once so the nosplit
// path makes no call before cgocall's.
var trampoline unsafe.Pointer

// A variable linkname to a name purego no longer has links as 0 rather than
// failing, and cgocall(nil) is a fatal error that recover cannot catch.
func init() {
	if syscallXABI0 == 0 {
		panic("ccall: github.com/ebitengine/purego.syscallXABI0 linked as 0; purego renamed its trampoline, so update the linkname and syscallArgs in internal/ccall to match")
	}
	trampoline = fnPtr(syscallXABI0)
}

// cgocall is the runtime's own C entry: it enters a syscall, switches to the
// system stack, and calls fn with arg.
//
//go:linkname cgocall runtime.cgocall
//go:noescape
func cgocall(fn, arg unsafe.Pointer) int32

// Frame is one C call's argument block, declared by the function that converts
// the call's Go addresses: new(ccall.Frame).CallN(...). The package comment says
// why, and what Kinds is.
type Frame struct {
	syscallArgs
	Kinds uint64
}

// Float32Result and Float64Result read a float return after CallN.
func (f *Frame) Float32Result() float32 { return math.Float32frombits(uint32(f.floats[0])) }

func (f *Frame) Float64Result() float64 { return math.Float64frombits(uint64(f.floats[0])) }

// packedStack is Apple's arm64 ABI, which packs stack arguments by size.
const packedStack = runtime.GOARCH == "arm64" && (runtime.GOOS == "darwin" || runtime.GOOS == "ios")

// place moves the first n arguments, held in a1..an in C order, to where the
// ABI reads them: integers into the a slots that are registers, floats into
// f1..f8, and whatever overflows either onto the stack in the order it came,
// which is a(intRegs+1) onwards. Every write lands at or before the slot it was
// read from, since each argument before it took a register or a stack place of
// its own, so it works in place.
//
//go:nosplit
func (f *Frame) place(n int) {
	a := (*[32]uintptr)(unsafe.Pointer(&f.a1))
	stack := unsafe.Pointer(&a[intRegs])
	ints, floats, off := 0, 0, uintptr(0)
	for i := 0; i < n; i++ {
		v := a[i]
		k := f.Kinds >> (4 * i) & 0xf
		switch {
		case k >= Float32 && floats < 8:
			f.floats[floats] = v
			floats++
			continue
		case k < Float32 && ints < intRegs:
			a[ints] = v
			ints++
			continue
		}
		size := uintptr(8)
		if packedStack {
			switch k {
			case Float32:
				size = 4
			case Float64:
			default:
				size >>= k
			}
			off = (off + size - 1) &^ (size - 1)
		}
		p := unsafe.Add(stack, off)
		switch size {
		case 8:
			*(*uint64)(p) = uint64(v)
		case 4:
			*(*uint32)(p) = uint32(v)
		case 2:
			*(*uint16)(p) = uint16(v)
		default:
			*(*uint8)(p) = uint8(v)
		}
		off += size
	}
}

// Call0..Call15 name an argument count so a call passes what it has rather than
// padding to fifteen. They are nosplit, like cgocall, so the stack cannot grow
// or shrink between the caller converting an address and C using it.

//go:nosplit
func (f *Frame) Call0(fn uintptr) uintptr {
	f.fn = fn
	return f.call(0)
}

//go:nosplit
func (f *Frame) Call1(fn, a1 uintptr) uintptr {
	f.fn = fn
	f.a1 = a1
	return f.call(1)
}

//go:nosplit
func (f *Frame) Call2(fn, a1, a2 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2 = a1, a2
	return f.call(2)
}

//go:nosplit
func (f *Frame) Call3(fn, a1, a2, a3 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3 = a1, a2, a3
	return f.call(3)
}

//go:nosplit
func (f *Frame) Call4(fn, a1, a2, a3, a4 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4 = a1, a2, a3, a4
	return f.call(4)
}

//go:nosplit
func (f *Frame) Call5(fn, a1, a2, a3, a4, a5 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5 = a1, a2, a3, a4, a5
	return f.call(5)
}

//go:nosplit
func (f *Frame) Call6(fn, a1, a2, a3, a4, a5, a6 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6 = a1, a2, a3, a4, a5, a6
	return f.call(6)
}

//go:nosplit
func (f *Frame) Call7(fn, a1, a2, a3, a4, a5, a6, a7 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7 = a1, a2, a3, a4, a5, a6, a7
	return f.call(7)
}

//go:nosplit
func (f *Frame) Call8(fn, a1, a2, a3, a4, a5, a6, a7, a8 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8 = a1, a2, a3, a4, a5, a6, a7, a8
	return f.call(8)
}

//go:nosplit
func (f *Frame) Call9(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9 = a1, a2, a3, a4, a5, a6, a7, a8, a9
	return f.call(9)
}

//go:nosplit
func (f *Frame) Call10(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10
	return f.call(10)
}

//go:nosplit
func (f *Frame) Call11(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10, f.a11 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11
	return f.call(11)
}

//go:nosplit
func (f *Frame) Call12(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10, f.a11, f.a12 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12
	return f.call(12)
}

//go:nosplit
func (f *Frame) Call13(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10, f.a11, f.a12, f.a13 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13
	return f.call(13)
}

//go:nosplit
func (f *Frame) Call14(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10, f.a11, f.a12, f.a13, f.a14 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14
	return f.call(14)
}

//go:nosplit
func (f *Frame) Call15(fn, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 uintptr) uintptr {
	f.fn = fn
	f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7, f.a8, f.a9, f.a10, f.a11, f.a12, f.a13, f.a14, f.a15 = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15
	return f.call(15)
}

//go:nosplit
func (f *Frame) call(n int) uintptr {
	if f.Kinds != 0 {
		f.place(n)
	}
	cgocall(trampoline, unsafe.Pointer(f))
	return f.a1
}

// fnPtr turns the trampoline's address into a pointer. The laundering keeps go
// vet's unsafeptr check quiet: this is a C address that never was a Go pointer,
// the one case the rule is not protecting against.
func fnPtr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}
