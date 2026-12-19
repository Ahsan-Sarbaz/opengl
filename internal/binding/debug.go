package binding

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/ccall"
)

// DebugFunc is a GL_KHR_debug or GL_ARB_debug_output message callback, and
// DebugFuncAMD GL_AMD_debug_output's, which has no type and orders the rest
// differently.
type (
	DebugFunc    = func(source, gltype, id, severity uint32, length int32, message string, userParam unsafe.Pointer)
	DebugFuncAMD = func(id, category, severity uint32, length int32, message string, userParam unsafe.Pointer)
)

// DebugLog delivers GL's debug messages to a Go function without GL ever
// calling Go.
//
// A Go function GL calls back runs on the stack of the goroutine whose call
// produced the message, while that call is still in C, and the runtime may grow
// or shrink that stack -- moving it -- whenever Go code runs. These bindings
// hand C addresses on that stack: the call's argument block, and whatever
// out-parameters the caller declared locally, which is what makes a call
// allocate nothing. Moved under C, every one of them is a write into freed
// memory. cgo copes by moving pointer arguments to the heap and adjusting its
// result slot afterwards; this binding does neither, so it never lets Go run
// inside a call.
//
// Instead GL is given no callback, which makes it keep messages in the
// context's log, and every wrapper ends by draining that log into the Go
// function while one is set: after the call that produced the messages has
// returned, on its thread, in its wrapper. While none is set that costs each
// call one load.
type DebugLog struct {
	state atomic.Pointer[debugState]
	bufs  sync.Pool
}

type debugState struct {
	amd       bool
	fn        DebugFunc
	fnAMD     DebugFuncAMD
	userParam unsafe.Pointer
	getLog    *uintptr // the glGetDebugMessageLog entry point, read at each drain
	size      int
}

const maxDebugMessageLength = 0x9143 // GL_MAX_DEBUG_MESSAGE_LENGTH, the same value for ARB and AMD

// Set makes fn the function messages go to, clearing any C callback with
// setCallback so that GL logs instead; a nil fn stops delivery. getLog is the
// matching glGetDebugMessageLog entry point, and getIntegerv sizes the buffer.
func (d *DebugLog) Set(fn DebugFunc, userParam unsafe.Pointer, setCallback uintptr, getLog *uintptr, getIntegerv uintptr) {
	d.set(&debugState{fn: fn, userParam: userParam, getLog: getLog}, fn == nil, setCallback, getIntegerv)
}

// SetAMD is Set for glDebugMessageCallbackAMD.
func (d *DebugLog) SetAMD(fn DebugFuncAMD, userParam unsafe.Pointer, setCallback uintptr, getLog *uintptr, getIntegerv uintptr) {
	d.set(&debugState{amd: true, fnAMD: fn, userParam: userParam, getLog: getLog}, fn == nil, setCallback, getIntegerv)
}

func (d *DebugLog) set(s *debugState, off bool, setCallback, getIntegerv uintptr) {
	new(ccall.Frame).Call2(setCallback, 0, 0)
	if off {
		// Clearing the AMD callback must not stop the KHR one, or the other
		// way round.
		if cur := d.state.Load(); cur != nil && cur.amd == s.amd {
			d.state.CompareAndSwap(cur, nil)
		}
		return
	}
	n := int32(1024)
	if getIntegerv != 0 {
		new(ccall.Frame).Call2(getIntegerv, maxDebugMessageLength, uintptr(unsafe.Pointer(&n)))
	}
	s.size = max(int(n), 1)
	d.state.Store(s)
}

// Drain delivers whatever the current context has logged, if a function is
// set. Generated wrappers call it after every call; inlined, the check is all it
// costs when none is.
func (d *DebugLog) Drain() {
	if s := d.state.Load(); s != nil {
		d.drain(s)
	}
}

// drain holds no lock while the function runs, which may make GL calls of its
// own and so drain again.
func (d *DebugLog) drain(s *debugState) {
	getLog := *s.getLog
	if getLog == 0 {
		return
	}
	bp, _ := d.bufs.Get().(*[]byte)
	if bp == nil || len(*bp) < s.size {
		b := make([]byte, s.size)
		bp = &b
	}
	defer d.bufs.Put(bp)
	buf := *bp
	// One at a time, so a message is never left in the log for not fitting
	// beside another.
	for {
		var a, b, id, severity uint32
		var length int32
		var got uintptr
		if s.amd {
			// count, bufsize, categories, severities, ids, lengths, message
			got = new(ccall.Frame).Call7(getLog, 1, uintptr(len(buf)), uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&severity)),
				uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&buf[0])))
		} else {
			// count, bufSize, sources, types, ids, severities, lengths, messageLog
			got = new(ccall.Frame).Call8(getLog, 1, uintptr(len(buf)), uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)),
				uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&severity)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&buf[0])))
		}
		if uint32(got) == 0 {
			return
		}
		// The log's length counts the NUL, which a callback's does not.
		msg := buf[:max(0, min(int(length), len(buf)))]
		for i, c := range msg {
			if c == 0 {
				msg = msg[:i]
				break
			}
		}
		if s.amd {
			s.fnAMD(id, a, severity, int32(len(msg)), string(msg), s.userParam)
		} else {
			s.fn(a, b, id, severity, int32(len(msg)), string(msg), s.userParam)
		}
	}
}
