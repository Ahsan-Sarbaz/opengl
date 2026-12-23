// Package opengl is an OpenGL binding: the whole of GL 4.6 core and its
// extensions, generated from the Khronos registry and called through
// github.com/oozl-ui/ccall, with no cgo.
//
// Names and types are go-gl's -- glDrawArrays is DrawArrays, GL_TRIANGLES is
// TRIANGLES, a GLsizeiptr is an int -- and so are Ptr, PtrOffset, Str, Strs,
// GoStr, DebugProc and the WithOffset forms, so code written against go-gl's
// v4.6-core package changes its import path and its Init call.
//
// # Loading
//
// Nothing resolves until Init, and Init needs the context current on the
// calling thread. Pass the windowing library's resolver, such as GLFW's
// GetProcAddress, or DefaultProcAddress to ask the OS loader directly:
//
//	missing := opengl.Init(opengl.DefaultProcAddress)
//
// Init keeps an entry point only if the context provides it: its GL version is
// at or below the context's, or the context lists one of the extensions that
// define it. An address alone does not say that: glXGetProcAddress answers for
// any name at all, and libGL and macOS export more than a given context
// supports. What the context lacks stays nil, and calling it panics naming it.
// The package is generated for GL 4.6 and most contexts are not, so missing is
// expected to be non-empty and is not an error; check what you need with
// MissingBelow, Supported or MustSupport.
//
// # Several contexts
//
// The entry points are package state, so they serve one context at a time:
// each Init replaces what the last one resolved, and no GL call may be in
// flight on another goroutine while it runs. What Supported and MissingBelow
// report is the context Init ran with.
//
// Everywhere but Windows an address serves every context of the same driver,
// so one Init is enough, made with any of them current. On Windows
// wglGetProcAddress answers for the current context: Microsoft documents its
// addresses as shared by the contexts of one pixel format and promises nothing
// beyond that, so call Init again after making any new context current, a
// second one or one recreated after a device loss.
//
// # Threads
//
// A GL context is current on an OS thread, so the goroutine making GL calls has
// to stay on that thread: runtime.LockOSThread, typically from an init
// function of the main package so the main thread is the one locked.
//
// # Cost
//
// Every command calls GL through a ccall.Frame: no reflection and nothing
// allocated, floats included. Nothing calls back into Go during a GL call, which
// is why a DebugProc is fed from the context's message log; see DebugProc.
//
//go:generate go run ./internal/cmd/glgen
package opengl

import "github.com/oozl-ui/opengl/internal/binding"

var table = binding.Table{Pkg: "opengl", Procs: procs[:]}

// Init resolves every entry point through get, keeping those the current
// context provides, and returns the names of the rest, sorted. get must return
// 0 for a name it does not know.
//
// Calling it again re-resolves everything against whichever context is current
// then; see the package documentation for when that is needed.
func Init(get func(name string) uintptr) []string { return table.Init(get) }

// Supported reports whether the last Init kept an entry point. The name is the
// C one: Supported("glDrawArrays"), not "DrawArrays". Before Init, and for a
// name this package does not have, it is false.
func Supported(name string) bool { return table.Supported(name) }

// MissingBelow returns every entry point introduced at or below a GL version
// that the last Init did not keep, sorted. Empty means the context has all of
// that version. Before Init it is every one of them.
//
// This is the check a renderer wants: "I need GL 3.3" is a claim about a
// version, and the registry is what knows which entry points that is.
// Extension-only entry points are never counted, since no version promises
// them.
func MissingBelow(version float64) []string { return table.MissingBelow(version) }

// MustSupport returns an error naming every one of names that is not
// Supported, so a renderer can fail at startup with a useful message instead
// of panicking mid-frame. Pass the C names.
func MustSupport(names ...string) error { return table.MustSupport(names...) }

// ContextVersion is the GL version the last Init read from the context, 0
// before Init or if the context did not say.
func ContextVersion() float64 { return table.Version() }

// HasExtension reports whether the context of the last Init lists ext:
// HasExtension("GL_KHR_debug").
func HasExtension(ext string) bool { return table.HasExtension(ext) }

// DefaultProcAddress resolves through the OS's own GL library, for a caller
// with no windowing library to ask: OpenGL.framework on macOS, libGL with
// glXGetProcAddress on Linux and the BSDs, and opengl32.dll with
// wglGetProcAddress on Windows. It returns 0 for a name it cannot find, but
// glXGetProcAddressARB answers for any name, so on Linux an address is no
// answer; Init is what decides. A context made through EGL needs
// eglGetProcAddress, from the windowing library, instead.
func DefaultProcAddress(name string) uintptr { return osLib.Proc(name) }

// unresolved is what a generated wrapper calls in place of an entry point that
// is still zero.
//
//go:noinline
func unresolved(name string) { binding.Unresolved("opengl", name) }
