// Package gles is an OpenGL ES binding: the whole of OpenGL ES 3.2 and its
// extensions, generated from the Khronos registry and called through
// github.com/oozl-ui/ccall, with no cgo.
//
// It is the opengl package's sibling and works the same way; see that
// package's documentation for loading, threads and contexts. The differences
// are what OpenGL ES is: versions are ES versions, so MissingBelow(3.0) asks
// for ES 3.0, and the loader is EGL's.
//
// # Loading
//
// Nothing resolves until Init, and Init needs the context current on the
// calling thread. Pass the windowing library's resolver, or DefaultProcAddress
// to ask libGLESv2 and EGL directly:
//
//	missing := gles.Init(gles.DefaultProcAddress)
//
// Init keeps an entry point only if the context provides it: its ES version is
// at or below the context's, or the context lists one of the extensions that
// define it. eglGetProcAddress may answer for names the context does not have,
// and before EGL 1.5 it answers for extensions only, which is why
// DefaultProcAddress asks the library's exports first.
//
//go:generate go run ../internal/cmd/glgen -api gles2 -version 3.2 -pkg gles -out .
package gles

import "github.com/oozl-ui/opengl/internal/binding"

var table = binding.Table{Pkg: "gles", ES: true, Procs: procs[:]}

// Init resolves every entry point through get, keeping those the current
// context provides, and returns the names of the rest, sorted. get must return
// 0 for a name it does not know. Calling it again re-resolves everything
// against whichever context is current then.
func Init(get func(name string) uintptr) []string { return table.Init(get) }

// Supported reports whether the last Init kept an entry point. The name is the
// C one: Supported("glDrawArrays"). Before Init, and for a name this package
// does not have, it is false.
func Supported(name string) bool { return table.Supported(name) }

// MissingBelow returns every entry point introduced at or below an OpenGL ES
// version that the last Init did not keep, sorted. Empty means the context has
// all of that version. Before Init it is every one of them. Extension-only
// entry points are never counted.
func MissingBelow(version float64) []string { return table.MissingBelow(version) }

// MustSupport returns an error naming every one of names that is not
// Supported. Pass the C names.
func MustSupport(names ...string) error { return table.MustSupport(names...) }

// ContextVersion is the OpenGL ES version the last Init read from the context,
// 0 before Init or if the context did not say.
func ContextVersion() float64 { return table.Version() }

// HasExtension reports whether the context of the last Init lists ext.
func HasExtension(ext string) bool { return table.HasExtension(ext) }

// DefaultProcAddress resolves through libGLESv2, and through EGL's
// eglGetProcAddress for what it does not export, for a caller with no
// windowing library to ask. On Linux and the BSDs those are the system's; on
// macOS and Windows, which have none, they are ANGLE's, found where the OS
// looks for a library by name: beside the executable, or on DYLD_LIBRARY_PATH
// or PATH. It returns 0 for a name it cannot find, though eglGetProcAddress may
// answer for a name the driver lacks; Init is what decides.
func DefaultProcAddress(name string) uintptr { return osLib.Proc(name) }

// unresolved is what a generated wrapper calls in place of an entry point that
// is still zero.
//
//go:noinline
func unresolved(name string) { binding.Unresolved("gles", name) }
