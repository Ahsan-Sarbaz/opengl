package opengl

import "github.com/Ahsan-Sarbaz/opengl/internal/binding"

// opengl32.dll exports GL 1.1 and nothing later; everything since comes from
// wglGetProcAddress, which answers only with a context current, and for that
// context.
var osLib = binding.Lib{
	Names:    []string{"opengl32.dll"},
	ProcAddr: []string{"wglGetProcAddress"},
}
