//go:build linux || freebsd || netbsd

package opengl

import "github.com/Ahsan-Sarbaz/opengl/internal/binding"

// libGL exports the core API directly and the rest through glXGetProcAddress,
// whose ARB form is the one the Linux OpenGL ABI guarantees; GLX 1.4 added the
// other. Both answer for more than a
// given context has, which is why Init checks versions and extensions.
// libOpenGL is glvnd's GL without GLX, where only the exports are reachable.
var osLib = binding.Lib{
	Names:    []string{"libGL.so.1", "libGL.so", "libOpenGL.so.0"},
	ProcAddr: []string{"glXGetProcAddressARB", "glXGetProcAddress"},
}
