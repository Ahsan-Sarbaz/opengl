package binding

import (
	"sync"
	"syscall"
	"unsafe"
)

// Lib resolves entry points from the first of Names that loads: through the
// first of ProcAddr it exports (wglGetProcAddress, eglGetProcAddress), then its
// own exports. opengl32.dll exports GL 1.1 and nothing later, so the order
// matters. ProcAddrLib, if set, is where that function lives instead.
type Lib struct {
	Names       []string
	ProcAddrLib []string
	ProcAddr    []string

	once     sync.Once
	h        syscall.Handle
	procAddr uintptr
	wgl      bool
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
		if h == 0 {
			break
		}
		if p, err := syscall.GetProcAddress(h, n); err == nil && p != 0 {
			l.procAddr, l.wgl = p, n == "wglGetProcAddress"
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
	if l.procAddr != 0 {
		b, err := syscall.BytePtrFromString(name)
		if err != nil {
			return 0
		}
		r, _, _ := syscall.SyscallN(l.procAddr, uintptr(unsafe.Pointer(b)))
		// wglGetProcAddress fails with 1, 2, 3 or -1 as well as 0, depending on
		// the driver; stored, any of them would be called.
		switch {
		case r == 0, l.wgl && (r == 1 || r == 2 || r == 3 || r == ^uintptr(0)):
		default:
			return r
		}
	}
	p, err := syscall.GetProcAddress(l.h, name)
	if err != nil {
		return 0
	}
	return p
}

func load(names []string) syscall.Handle {
	for _, n := range names {
		if h, err := syscall.LoadLibrary(n); err == nil {
			return h
		}
	}
	return 0
}
