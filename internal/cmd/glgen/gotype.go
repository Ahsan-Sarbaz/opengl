package main

import (
	"fmt"
	"strings"
)

// baseTypes maps a GL typedef to the Go type with the same layout. The choices
// are go-gl's wherever go-gl's are right, so code written against it keeps
// compiling. Every width below is the khrplatform.h one on LP64 and LLP64
// alike: GLsizeiptr and GLintptr are khronos_ssize_t and khronos_intptr_t,
// pointer-sized on both, so int.
var baseTypes = map[string]string{
	"void":        "",
	"GLvoid":      "",
	"GLenum":      "uint32",
	"GLboolean":   "bool",
	"GLbitfield":  "uint32",
	"GLbyte":      "int8",
	"GLubyte":     "uint8",
	"GLshort":     "int16",
	"GLushort":    "uint16",
	"GLint":       "int32",
	"GLuint":      "uint32",
	"GLclampx":    "int32",
	"GLsizei":     "int32",
	"GLfloat":     "float32",
	"GLclampf":    "float32",
	"GLdouble":    "float64",
	"GLclampd":    "float64",
	"GLchar":      "uint8",
	"GLcharARB":   "uint8",
	"GLhalf":      "uint16",
	"GLhalfARB":   "uint16",
	"GLhalfNV":    "uint16",
	"GLfixed":     "int32",
	"GLintptr":    "int",
	"GLintptrARB": "int",
	"GLsizeiptr":  "int",

	"GLsizeiptrARB": "int",
	"GLint64":       "int64",
	"GLint64EXT":    "int64",
	"GLuint64":      "uint64",
	"GLuint64EXT":   "uint64",
	// void* on Apple and unsigned int everywhere else, so a type of its own
	// with a definition per platform. go-gl's uint32 truncates it on macOS.
	"GLhandleARB": "HandleARB",
	// typedef struct __GLsync *GLsync: an opaque driver pointer, uintptr as
	// go-gl has it, since nothing in Go ever dereferences it.
	"GLsync":               "uintptr",
	"GLvdpauSurfaceNV":     "int", // typedef GLintptr
	"GLeglClientBufferEXT": "unsafe.Pointer",
	"GLeglImageOES":        "unsafe.Pointer",
	"GLDEBUGPROC":          "DebugProc",
	"GLDEBUGPROCARB":       "DebugProc",
	"GLDEBUGPROCKHR":       "DebugProc",
	"GLDEBUGPROCAMD":       "DebugProcAMD",
	// A function pointer, returned for the caller to call: unsafe.Pointer, as
	// go-gl has it.
	"GLVULKANPROCNV": "unsafe.Pointer",
	"GLclampb":       "int8",
	"GLclampui":      "uint32",
	"GLclampus":      "uint16",
	"GLclampbNV":     "int8",
}

// opaque are the C struct types the registry names only through a pointer.
var opaque = map[string]bool{"struct _cl_context": true, "struct _cl_event": true}

// goType converts a C declaration from the registry into a Go type.
//
// The registry writes a type as text with the stars in it, so this counts
// indirection rather than pattern-matching whole declarations. A pointer to void
// or to an opaque struct is an address, not a pointer to anything Go has.
func goType(ctype string) (string, error) {
	t := strings.ReplaceAll(ctype, "const", " ")
	stars := strings.Count(t, "*")
	t = strings.ReplaceAll(t, "*", " ")
	t = strings.Join(strings.Fields(t), " ")
	if opaque[t] {
		if stars == 0 {
			return "", fmt.Errorf("%q passed by value", ctype)
		}
		return strings.Repeat("*", stars-1) + "unsafe.Pointer", nil
	}
	base, ok := baseTypes[t]
	if !ok {
		return "", fmt.Errorf("unmapped GL type %q (from %q)", t, ctype)
	}
	switch {
	case stars == 0:
		return base, nil
	case base == "": // void* and GLvoid*
		return strings.Repeat("*", stars-1) + "unsafe.Pointer", nil
	case base == "DebugProc" || base == "DebugProcAMD":
		return "", fmt.Errorf("%q: a pointer to a callback", ctype)
	default:
		return strings.Repeat("*", stars) + base, nil
	}
}

// kind is how internal/ccall places an argument of type t: its ccall Kind
// constant, by name. HandleARB is pointer-sized where the ABI packs stack
// arguments by size, which is Apple's arm64, so it counts as 8 bytes.
func kind(t string) string {
	switch t {
	case "float32":
		return "Float32"
	case "float64":
		return "Float64"
	case "int32", "uint32":
		return "Int32"
	case "int16", "uint16":
		return "Int16"
	case "int8", "uint8", "bool":
		return "Int8"
	}
	return "Int"
}

func isFloat(t string) bool { return t == "float32" || t == "float64" }

func isPointer(t string) bool { return t == "unsafe.Pointer" || strings.HasPrefix(t, "*") }

func isCallback(t string) bool { return t == "DebugProc" || t == "DebugProcAMD" }

// reserved are the names a parameter cannot keep: Go's keywords, the
// predeclared identifiers a wrapper body uses, and the wrapper's own names.
// go-gl prefixes a keyword with x, and so does this.
var reserved = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,

	"bool": true, "byte": true, "int": true, "int8": true, "int16": true, "int32": true,
	"int64": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"uintptr": true, "float32": true, "float64": true, "string": true, "len": true,
	"cap": true, "copy": true, "new": true, "make": true, "nil": true, "true": true,
	"false": true, "min": true, "max": true,

	"unsafe": true, "runtime": true, "ccall": true, "binding": true,
	"unresolved": true, "fr": true, "r1": true, "HandleARB": true,
	"DebugProc": true, "DebugProcAMD": true,
}

// local is the name of the wrapper's i'th converted argument, which reserved
// keeps any parameter from having.
func local(i int) string { return fmt.Sprintf("c%d", i) }

func init() {
	for i := range 16 {
		reserved[local(i)] = true
	}
}

func paramName(n string) string {
	if reserved[n] {
		return "x" + n
	}
	return n
}

// exportName strips the gl prefix from a command and the GL_ prefix from an
// enum. A digit cannot start an identifier, so GL_2D and friends keep it.
func exportName(n string) string {
	switch {
	case strings.HasPrefix(n, "GL_"):
		s := strings.TrimPrefix(n, "GL_")
		if s[0] >= '0' && s[0] <= '9' {
			return n
		}
		return s
	case strings.HasPrefix(n, "gl"):
		return strings.TrimPrefix(n, "gl")
	}
	return n
}
