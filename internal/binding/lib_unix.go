//go:build darwin || linux || freebsd || netbsd

package binding

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/ccall"
	"github.com/ebitengine/purego"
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
	h        uintptr
	procAddr uintptr
}

func (l *Lib) open() {
	l.h = dlopen(l.Names)
	if l.h == 0 {
		return
	}
	h := l.h
	if len(l.ProcAddrLib) > 0 {
		h = dlopen(l.ProcAddrLib)
	}
	for _, n := range l.ProcAddr {
		if p := dlsym(h, n); p != 0 {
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
	if p := dlsym(l.h, name); p != 0 {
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

func dlopen(names []string) uintptr {
	for _, n := range names {
		if h, err := purego.Dlopen(n, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err == nil && h != 0 {
			return h
		}
	}
	return 0
}

func dlsym(h uintptr, name string) uintptr {
	if h == 0 {
		return 0
	}
	p, err := purego.Dlsym(h, name)
	if err != nil {
		return 0
	}
	return p
}
