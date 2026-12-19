//go:build darwin || linux || freebsd || netbsd

package binding

import (
	"runtime"
	"sync"
	"unsafe"

	"sarbaz.dev/ccall"
)

// Lib resolves entry points from the first of Names that opens: dlsym first,
// then the first of ProcAddr it exports (glXGetProcAddressARB, eglGetProcAddress)
// for what the library does not export itself. ProcAddrLib, if set, is where
// that function lives instead.
type Lib struct {
	Names       []string
	ProcAddrLib []string
	ProcAddr    []string

	once     sync.Once
	h        ccall.Library
	procAddr uintptr
}

func (l *Lib) open() {
	l.h = load(l.Names)
	if l.h == 0 {
		return
	}
	h := l.h
	if len(l.ProcAddrLib) > 0 {
		h = load(l.ProcAddrLib)
	}
	for _, n := range l.ProcAddr {
		if p := lookup(h, n); p != 0 {
			l.procAddr = p
			return
		}
	}
}

// Proc returns name's address, or 0.
func (l *Lib) Proc(name string) uintptr {
	l.once.Do(l.open)
	if l.h == 0 {
		return 0
	}
	if p := lookup(l.h, name); p != 0 {
		return p
	}
	if l.procAddr == 0 {
		return 0
	}
	b := append([]byte(name), 0)
	p := new(ccall.Frame).Call1(l.procAddr, uintptr(unsafe.Pointer(&b[0])))
	runtime.KeepAlive(b)
	return p
}

// load opens the first of names that loads, or returns 0 if none does.
func load(names []string) ccall.Library {
	h, err := ccall.Open(names...)
	if err != nil {
		return 0
	}
	return h
}

// lookup returns name's address in h, or 0.
func lookup(h ccall.Library, name string) uintptr {
	if h == 0 {
		return 0
	}
	p, err := h.Lookup(name)
	if err != nil {
		return 0
	}
	return p
}
