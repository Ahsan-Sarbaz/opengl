// Package binding is what the opengl and gles packages share: resolving a
// generated table of entry points against a context, and the helpers for
// handing Go data to C.
package binding

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/ccall"
)

// Proc is one generated entry point. Ver is the API version that introduced it,
// or 0 if only extensions provide it; Gap, if set, is the versions from which
// and to which the core profile left it out; and Exts is every extension that
// provides it.
type Proc struct {
	Name string
	P    *uintptr
	Ver  float64
	Gap  [2]float64
	Exts []string
}

// promised reports whether version v's core profile has e.
func (e *Proc) promised(v float64) bool {
	return e.Ver > 0 && e.Ver <= v && !e.inGap(v)
}

func (e *Proc) inGap(v float64) bool { return e.Gap[1] > 0 && v >= e.Gap[0] && v < e.Gap[1] }

// Table is a package's entry points, sorted by name, and the state of the last
// Init.
type Table struct {
	Pkg   string // "opengl", for messages
	ES    bool   // an OpenGL ES API, whose version strings say so
	Procs []Proc

	resolved []bool
	version  float64
	compat   bool // a compatibility profile, which kept what the core one left out
	exts     map[string]bool
}

// The queries Init makes of the context it resolves against.
const (
	glExtensions    = 0x1F03
	glVersion       = 0x1F02
	glNumExtensions = 0x821D
	glProfileMask   = 0x9126
	compatBit       = 0x2
)

// Init resolves every entry point through get and keeps each one only if the
// context provides it: its version is at or below the context's, or the context
// lists one of its extensions. An address alone does not say that. On Linux
// glXGetProcAddress answers for any name at all, libGL exports stubs for the
// whole API whatever the context is, and macOS exports 4.1 to a 2.1 context.
// What is not kept is zeroed, so calling it panics naming it.
//
// It returns the names not kept, sorted.
func (t *Table) Init(get func(name string) uintptr) []string {
	for _, e := range t.Procs {
		*e.P = get(e.Name)
	}
	t.version = t.contextVersion()
	t.exts = t.contextExtensions()
	t.compat = t.compatibility()
	resolved := make([]bool, len(t.Procs))
	var absent []string
	for i, e := range t.Procs {
		ok := *e.P != 0 && t.provided(e)
		if !ok {
			*e.P = 0
			absent = append(absent, e.Name)
		}
		resolved[i] = ok
	}
	t.resolved = resolved
	return absent
}

func (t *Table) provided(e Proc) bool {
	if e.promised(t.version) || t.compat && e.Ver > 0 && e.inGap(t.version) {
		return true
	}
	for _, x := range e.Exts {
		if t.exts[x] {
			return true
		}
	}
	return false
}

// Version is the context version the last Init read, 0 before it or if the
// context did not say.
func (t *Table) Version() float64 { return t.version }

// HasExtension reports whether the context of the last Init lists ext.
func (t *Table) HasExtension(ext string) bool { return t.exts[ext] }

func (t *Table) addr(name string) uintptr {
	if i, ok := t.index(name); ok {
		return *t.Procs[i].P
	}
	return 0
}

// contextVersion reads GL_VERSION: "4.6.0 NVIDIA 550.54", "4.1 Metal - 89.4",
// "OpenGL ES 3.2 Mesa 24.0". A string of the other API's form is version 0,
// so nothing core is kept: this table's versions do not mean that API's.
func (t *Table) contextVersion() float64 {
	s := t.str(t.addr("glGetString"), glVersion)
	es := strings.HasPrefix(s, "OpenGL ES")
	if es != t.ES {
		return 0
	}
	if es {
		// "OpenGL ES 3.2", or "OpenGL ES-CM 1.1" for the 1.x profiles.
		_, s, _ = strings.Cut(s, " ES")
		s = strings.TrimLeft(s, "-CML")
		s = strings.TrimSpace(s)
	}
	end := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if end >= 0 {
		s = s[:end]
	}
	major, minor, _ := strings.Cut(s, ".")
	minor, _, _ = strings.Cut(minor, ".")
	v, err := strconv.ParseFloat(major+"."+minor, 64)
	if err != nil {
		return 0
	}
	return v
}

// contextExtensions reads the extensions the context lists. From 3.0 they are
// read one at a time; the single string is not available in a core profile.
func (t *Table) contextExtensions() map[string]bool {
	exts := map[string]bool{}
	if t.version >= 3 {
		getIntegerv, getStringi := t.addr("glGetIntegerv"), t.addr("glGetStringi")
		if getIntegerv == 0 || getStringi == 0 {
			return exts
		}
		var n int32
		new(ccall.Frame).Call2(getIntegerv, glNumExtensions, uintptr(unsafe.Pointer(&n)))
		for i := range max(n, 0) {
			exts[GoStr(cstr(new(ccall.Frame).Call2(getStringi, glExtensions, uintptr(i))))] = true
		}
		return exts
	}
	for _, name := range strings.Fields(t.str(t.addr("glGetString"), glExtensions)) {
		exts[name] = true
	}
	return exts
}

// compatibility reports whether the context keeps what the core profile
// removed, which the registry has the core profile do from 3.2: a context from
// 3.2 whose profile mask says so. Before 3.2 nothing has been removed.
func (t *Table) compatibility() bool {
	switch {
	case t.ES || t.version == 0:
		return false
	case t.version < 3.2:
		return true
	}
	getIntegerv := t.addr("glGetIntegerv")
	if getIntegerv == 0 {
		return false
	}
	var mask int32
	new(ccall.Frame).Call2(getIntegerv, glProfileMask, uintptr(unsafe.Pointer(&mask)))
	return mask&compatBit != 0
}

func (t *Table) str(getString uintptr, name uintptr) string {
	if getString == 0 {
		return ""
	}
	return GoStr(cstr(new(ccall.Frame).Call1(getString, name)))
}

func (t *Table) index(name string) (int, bool) {
	return slices.BinarySearchFunc(t.Procs, name, func(p Proc, n string) int { return strings.Compare(p.Name, n) })
}

// Supported reports whether the last Init kept name. False before Init and for
// a name this package does not have.
func (t *Table) Supported(name string) bool {
	i, ok := t.index(name)
	return ok && t.resolved != nil && t.resolved[i]
}

// MissingBelow returns every entry point version's core profile has that the
// last Init did not keep, sorted. Before Init that is all of them.
func (t *Table) MissingBelow(version float64) []string {
	var absent []string
	for i, e := range t.Procs {
		if e.promised(version) && (t.resolved == nil || !t.resolved[i]) {
			absent = append(absent, e.Name)
		}
	}
	return absent
}

// MustSupport returns an error naming every one of names that is not
// Supported.
func (t *Table) MustSupport(names ...string) error {
	var absent []string
	for _, n := range names {
		if !t.Supported(n) {
			absent = append(absent, n)
		}
	}
	switch {
	case len(absent) == 0:
		return nil
	case t.resolved == nil:
		return fmt.Errorf("%s: Init has not run, so nothing is resolved: %s", t.Pkg, strings.Join(absent, ", "))
	}
	return fmt.Errorf("%s: this context has no %s", t.Pkg, strings.Join(absent, ", "))
}

// Unresolved is what a generated wrapper calls in place of an entry point that
// is still zero. Out of line, so the check costs each call one compare.
//
//go:noinline
func Unresolved(pkg, name string) {
	panic(pkg + ": " + name + " did not resolve; check Supported or MustSupport before calling it")
}

// cstr turns a returned C string address into a pointer.
func cstr(u uintptr) *byte { return (*byte)(Addr(u)) }

// Save records every entry point and what the last Init found, and returns a
// function putting them back, for tests that point the table at fakes.
func (t *Table) Save() (restore func()) {
	ptrs := make([]uintptr, len(t.Procs))
	for i, e := range t.Procs {
		ptrs[i] = *e.P
	}
	saved := *t
	t.resolved, t.version, t.compat, t.exts = nil, 0, false, nil
	return func() {
		for i, e := range t.Procs {
			*e.P = ptrs[i]
		}
		*t = saved
	}
}
