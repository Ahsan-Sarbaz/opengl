package opengl

import (
	"unsafe"

	"github.com/Ahsan-Sarbaz/opengl/internal/binding"
)

var debugLog binding.DebugLog

// DebugProc is a GL_KHR_debug or GL_ARB_debug_output message callback, for
// DebugMessageCallback and DebugMessageCallbackARB. Same signature as go-gl's.
//
// GL is never handed a Go function, because one it called would run inside the
// GL call, where the runtime may move the stack that call's arguments are on.
// Instead DebugMessageCallback clears GL's own callback, so the context keeps
// its messages in its log, and every call drains that log into the callback
// once it returns: on the same thread, before the wrapper returns to its
// caller, with or without DEBUG_OUTPUT_SYNCHRONOUS. The callback may make GL
// calls of its own.
//
// The package holds callback and userParam until they are replaced, and a nil
// callback stops delivery. It is one callback for every context, delivering
// each message to the goroutine that calls into that context next.
type DebugProc func(
	source uint32,
	gltype uint32,
	id uint32,
	severity uint32,
	length int32,
	message string,
	userParam unsafe.Pointer,
)

// DebugProcAMD is GL_AMD_debug_output's callback, which orders its arguments
// differently and has no type. It is delivered the same way, from
// glGetDebugMessageLogAMD.
type DebugProcAMD func(
	id uint32,
	category uint32,
	severity uint32,
	length int32,
	message string,
	userParam unsafe.Pointer,
)
