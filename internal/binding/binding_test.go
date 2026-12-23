package binding

import (
	"runtime/debug"
	"slices"
	"testing"
	"unsafe"

	"github.com/oozl-ui/ccall"
)

func TestPtr(t *testing.T) {
	s := []uint32{1, 2}
	x := int16(3)
	type vertex struct{ x, y float32 }
	vs := []vertex{{1, 2}}
	for _, c := range []struct {
		in   any
		want unsafe.Pointer
	}{
		{nil, nil},
		{s, unsafe.Pointer(&s[0])},
		{s[:0], nil},
		{&x, unsafe.Pointer(&x)},
		{vs, unsafe.Pointer(&vs[0])},
		{uintptr(64), Addr(64)},
		{unsafe.Pointer(&x), unsafe.Pointer(&x)},
	} {
		if got := Ptr(c.in); got != c.want {
			t.Errorf("Ptr(%T) = %p, want %p", c.in, got, c.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("Ptr(42) did not panic")
		}
	}()
	Ptr(42)
}

func TestStrings(t *testing.T) {
	// A string ending in NUL is used in place.
	s := "color\x00"
	if p := Str(s); p != unsafe.StringData(s) || GoStr(p) != "color" {
		t.Error("Str copied a NUL-terminated string")
	}
	if GoStr(Str("plain")) != "plain" || GoStr(Str("")) != "" || GoStr(nil) != "" {
		t.Error("Str or GoStr lost a string")
	}
	cs, free := Strs("a", "bc\x00", "")
	defer free()
	got := unsafe.Slice(cs, 3)
	if GoStr(got[0]) != "a" || GoStr(got[1]) != "bc" || GoStr(got[2]) != "" {
		t.Errorf("Strs = %q %q %q", GoStr(got[0]), GoStr(got[1]), GoStr(got[2]))
	}
	if cs, _ := Strs(); cs != nil {
		t.Error("Strs() is not nil")
	}
	if n := testing.AllocsPerRun(100, func() { _ = Str("u_mvp\x00") }); n != 0 {
		t.Errorf("Str of a NUL-terminated string allocates %v", n)
	}
}

// fakeLog is a context's debug message log, and the GL entry points that
// touch it, as Go callbacks. The binding never hands GL one; here they stand in
// for the driver, on a stack grown in advance with the collector held off,
// since one moving the stack under C is what the binding avoids.
type fakeLog struct {
	msgs     []string
	callback uintptr // what the setter was last given
}

func (l *fakeLog) entryPoints(amd bool) (set, get, getIntegerv uintptr) {
	set = ccall.NewCallback(func(cb, user uintptr) uintptr { l.callback = cb; return 0 })
	getIntegerv = ccall.NewCallback(func(pname uintptr, out *int32) uintptr {
		if uint32(pname) == maxDebugMessageLength {
			*out = 64
		}
		return 0
	})
	write := func(id, length *uint32, buf *byte) uintptr {
		if len(l.msgs) == 0 {
			return 0
		}
		m := l.msgs[0]
		l.msgs = l.msgs[1:]
		*id = uint32(len(l.msgs))
		*length = uint32(len(m) + 1)
		copy(unsafe.Slice(buf, len(m)+1), m+"\x00")
		return 1
	}
	if amd {
		get = ccall.NewCallback(func(count, size uintptr, categories, severities, ids, lengths *uint32, buf *byte) uintptr {
			*categories, *severities = 0x9149, 0x9146 // DEBUG_CATEGORY_API_ERROR_AMD, DEBUG_SEVERITY_HIGH_AMD
			return write(ids, lengths, buf)
		})
		return
	}
	get = ccall.NewCallback(func(count, size uintptr, sources, types, ids, severities, lengths *uint32, buf *byte) uintptr {
		*sources, *types, *severities = 0x824A, 0x824C, 0x9146 // APPLICATION, ERROR, HIGH
		return write(ids, lengths, buf)
	})
	return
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

func TestDebugLog(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	onHeldStack(0, func() { testDebugLog(t) })
}

func testDebugLog(t *testing.T) {
	for _, amd := range []bool{false, true} {
		var d DebugLog
		l := &fakeLog{msgs: []string{"one", "two"}}
		set, get, getIntegerv := l.entryPoints(amd)
		user := new(int)
		var got []string
		var ids []uint32
		if amd {
			d.SetAMD(func(id, category, severity uint32, length int32, message string, userParam unsafe.Pointer) {
				if category != 0x9149 || severity != 0x9146 || int(length) != len(message) || userParam != unsafe.Pointer(user) {
					t.Errorf("AMD message %q: category %#x severity %#x length %d user %p", message, category, severity, length, userParam)
				}
				got, ids = append(got, message), append(ids, id)
			}, unsafe.Pointer(user), set, &get, getIntegerv)
		} else {
			d.Set(func(source, gltype, id, severity uint32, length int32, message string, userParam unsafe.Pointer) {
				if source != 0x824A || gltype != 0x824C || severity != 0x9146 || int(length) != len(message) || userParam != unsafe.Pointer(user) {
					t.Errorf("message %q: source %#x type %#x severity %#x length %d user %p", message, source, gltype, severity, length, userParam)
				}
				got, ids = append(got, message), append(ids, id)
			}, unsafe.Pointer(user), set, &get, getIntegerv)
		}
		if l.callback != 0 {
			t.Errorf("amd %v: GL was handed a callback, %#x", amd, l.callback)
		}
		d.Drain()
		if !slices.Equal(got, []string{"one", "two"}) || !slices.Equal(ids, []uint32{1, 0}) {
			t.Errorf("amd %v: delivered %q, ids %v", amd, got, ids)
		}
		// Clearing the other kind leaves this one; clearing this one stops it.
		if amd {
			d.Set(nil, nil, set, &get, getIntegerv)
		} else {
			d.SetAMD(nil, nil, set, &get, getIntegerv)
		}
		if d.state.Load() == nil {
			t.Errorf("amd %v: clearing the other callback stopped this one", amd)
		}
		if amd {
			d.SetAMD(nil, nil, set, &get, getIntegerv)
		} else {
			d.Set(nil, nil, set, &get, getIntegerv)
		}
		l.msgs = []string{"three"}
		d.Drain()
		if len(got) != 2 {
			t.Errorf("amd %v: delivered after clearing: %q", amd, got)
		}
	}
}

func TestDrainWithoutCallbackDoesNotAllocate(t *testing.T) {
	var d DebugLog
	if n := testing.AllocsPerRun(100, d.Drain); n != 0 {
		t.Errorf("Drain allocates %v with no callback", n)
	}
}
