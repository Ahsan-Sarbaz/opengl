package gles

import "github.com/Ahsan-Sarbaz/opengl/internal/binding"

// macOS has no OpenGL ES of its own; this is ANGLE's, by the names it ships
// under.
var osLib = binding.Lib{
	Names:       []string{"libGLESv2.dylib"},
	ProcAddrLib: []string{"libEGL.dylib"},
	ProcAddr:    []string{"eglGetProcAddress"},
}
