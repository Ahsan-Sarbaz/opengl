//go:build linux || freebsd || netbsd

package gles

import "github.com/Ahsan-Sarbaz/opengl/internal/binding"

var osLib = binding.Lib{
	Names:       []string{"libGLESv2.so.2", "libGLESv2.so"},
	ProcAddrLib: []string{"libEGL.so.1", "libEGL.so"},
	ProcAddr:    []string{"eglGetProcAddress"},
}
