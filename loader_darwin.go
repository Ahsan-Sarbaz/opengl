package opengl

import "github.com/Ahsan-Sarbaz/opengl/internal/binding"

// macOS has no proc-address call: every entry point the framework has is an
// exported symbol. It caps at GL 4.1 core, so a 4.6 binding leaves 4.2 onwards
// unresolved here, which Init reports rather than fails on.
var osLib = binding.Lib{Names: []string{"/System/Library/Frameworks/OpenGL.framework/OpenGL"}}
