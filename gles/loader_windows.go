package gles

import "github.com/oozl-ui/opengl/internal/binding"

// Windows has no OpenGL ES of its own; this is ANGLE's, by the names it ships
// under.
var osLib = binding.Lib{
	Names:       []string{"libGLESv2.dll"},
	ProcAddrLib: []string{"libEGL.dll"},
	ProcAddr:    []string{"eglGetProcAddress"},
}
