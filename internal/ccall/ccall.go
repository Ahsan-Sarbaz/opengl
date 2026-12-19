// Package ccall calls C functions the way cgo does, without cgo.
//
// The generated GL bindings in this module go through here rather than through
// purego's public SyscallN, for two reasons.
//
// SyscallN allocates. It is variadic and carries go:uintptrescapes, so its
// argument slice escapes and every call with an argument costs one allocation.
// A renderer makes thousands of calls a frame against a zero-allocation budget.
//
// The entry point underneath it does not allocate but is slower than it needs to
// be: it takes its argument block from a sync.Pool, because the obvious
// alternative -- a local struct -- escapes too, the compiler having no body to
// analyse for runtime.cgocall.
//
// go:noescape on the linknamed cgocall is what makes a local work, and it is not
// a fib: cgocall hands the pointer to a C call that returns before it does,
// which is the same promise cgo's own generated wrappers rely on with their own
// stack-allocated argument struct.
//
// # The stack must not move
//
// A binding passes a Go address as a uintptr, so the compiler treats it as a
// number: if the goroutine's stack is grown or shrunk and copied after the
// conversion and before cgocall, every pointer into it is adjusted except that
// one. C then writes an out-parameter into the freed old stack and the caller
// reads zero from the new one. A stack moves only in a function prologue's
// stack check, so the rule is that nothing between the conversion and cgocall
// may have one: the CallN methods are go:nosplit, as are cgocall and
// syscall.SyscallN, which relies on the same rule.
//
// That is why the caller supplies the Frame. A nosplit function's frame plus
// the deepest nosplit chain below it must fit in about 800 bytes, and the block
// alone is 344. A Frame declared in the function that converts the addresses
// was sized by that function's own prologue, which ran before the conversion.
// new(Frame) does not escape, so it costs no allocation. The generated bindings
// are go:noinline so each Frame stays in its binding: inlined, every call site
// would add the block to its caller's frame.
//
// # No Go inside a call
//
// The same rule rules out callbacks. A Go function C calls runs on the stack of
// the goroutine that made the call, while the call is still in C, and Go code
// may grow or shrink that stack -- moving it, Frame and out-parameters with it,
// so that C then writes into freed memory. cgo copes by moving pointer
// arguments to the heap and adjusting its result slot afterwards; this package
// does neither, so nothing called through it may call back into Go. The GL
// bindings never hand GL a Go function for that reason.
//
// # Arguments
//
// CallN takes a call's arguments in C order, floats included as their bits (F32
// and F64), and Kinds says which is which. Where each goes is the ABI's business,
// and the ABIs disagree:
//
//   - System V on amd64 and AAPCS64 on Linux and Windows number float arguments
//     apart from integer ones, so f(ptr, float, int) puts the int in the second
//     integer register, not the third. Integers past the registers go on the
//     stack in 8-byte slots.
//   - Apple's arm64 ABI does the same in registers but packs the stack: past the
//     eighth integer argument, each takes its own size at its own alignment, so
//     two uint32s share one 8-byte slot. glTexSubImage3D's format and type are
//     the ninth and tenth.
//   - Windows on amd64 numbers by position: the third argument goes in the third
//     integer register or the third float one, whichever its type is.
//
// A zero Kinds is a call of 8-byte integers and pointers, which every ABI places
// the same way, so it is passed as is.
//
// # Cost
//
// One libc call (strlen) on an Apple M4 Max, from the benchmarks in this
// package, median of ten runs:
//
//	purego.SyscallN       56.6 ns   1 alloc
//	its pooled entry      44.3 ns   0 allocs
//	Frame.Call1           24.3 ns   0 allocs
//	Call1 via asmcgocall  14.7 ns   0 allocs
//
// Cost is flat in argument count: the block is a fixed size whatever the call
// takes.
//
// # Why not asmcgocall
//
// The last row above is rejected, and measured rather than argued about.
// Dropping cgocall for asmcgocall skips entersyscall, so the goroutine stays
// runnable as far as the scheduler knows; sysmon sees it running past its slice
// and preempts it by sending SIGURG to a thread that is inside C, and the C call
// takes the signal. Over ten runs here, a 200 ms usleep took 200 to 205 ms
// through cgocall and returned after 16 to 65 microseconds through asmcgocall.
//
// A graphics driver blocks in ioctl or poll for a buffer swap, for a fence wait,
// and for mapping memory the GPU still holds. Every one of those would be a call
// the runtime is interrupting. Ten nanoseconds does not buy that.
//
// The asmcgocall half of the comparison is behind the `ccall_asmprobe` tag and
// needs `-ldflags=-checklinkname=0`, since Go 1.27's linker refuses a pull
// linkname to runtime.asmcgocall:
//
//	go test -tags ccall_asmprobe -ldflags=-checklinkname=0 -bench . ./internal/ccall/
//
// # Windows on amd64
//
// purego has no trampoline there, so a Frame goes through syscall.SyscallN,
// whose arguments do not escape and which loads the first four into the float
// registers as well as the integer ones, which is what a positional ABI needs.
//
// # Coupling
//
// The linknames reach into purego's internals, which is a real dependency on
// another module's unexported names. TestRawCallMatchesSyscallN calls this path
// and purego's own against the same function and fails if they ever disagree,
// TestArgsBlockMatchesPuregoLayout fails if the block is shorter than purego's,
// so an upgrade that reshapes them breaks a test rather than a renderer.
package ccall

import "math"

// The kind of one argument, four bits each in Frame.Kinds, argument i at bits
// 4i to 4i+3. Int is 0, so a Kinds names only what is not an 8-byte integer.
const (
	Int     = 0 // an 8-byte integer or a pointer
	Int32   = 1
	Int16   = 2
	Int8    = 3
	Float32 = 4
	Float64 = 5
)

// F32 and F64 are a float argument as CallN takes it.
func F32(x float32) uintptr { return uintptr(math.Float32bits(x)) }

func F64(x float64) uintptr { return uintptr(math.Float64bits(x)) }
