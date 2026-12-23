# opengl

OpenGL 4.6 and OpenGL ES 3.2 bindings for Go, generated from the Khronos
registry and called through
[github.com/oozl-ui/ccall](https://pkg.go.dev/github.com/oozl-ui/ccall). No cgo.

- **The whole API.** `opengl` is GL 4.6 core plus every extension the core
  profile supports: 1287 commands, 2224 enums, 246 extensions. `opengl/gles`
  is OpenGL ES 3.2 plus its extensions: 902 commands, 2477 enums, 326
  extensions. A new GL version is a regeneration, not an edit.
- **go-gl's names and types.** `glDrawArrays` is `DrawArrays`, `GL_TRIANGLES`
  is `TRIANGLES`, a `GLsizeiptr` is an `int`, and `Ptr`, `Str`, `Strs`, `GoStr`,
  `PtrOffset`, `DebugProc` and the `WithOffset` forms are there, so code
  written for go-gl's `v4.6-core` package changes its import path and its
  `Init` call.
- **Calls allocate nothing**, floats and out-parameters included. Every command
  calls GL through a `ccall.Frame`, which reaches the runtime's C call path
  without an allocation and puts each argument where the
  platform's C ABI wants it.
- **What resolved is what the context has.** `Init` keeps an entry point only
  if the current context's version or extension list provides it, so
  `Supported` and `MissingBelow` are true on Linux, where `glXGetProcAddress`
  answers for any name at all.
- **No C toolchain.** `CGO_ENABLED=0` builds and cross-compiles work.

```sh
go get github.com/oozl-ui/opengl
```

## Use

Make a context current, then resolve against it. A windowing library's
resolver works, and so does the OS loader:

```go
func init() { runtime.LockOSThread() } // GL calls stay on the thread whose context is current

// ... create a window and a GL context, and make it current

gl.Init(gl.DefaultProcAddress)
if missing := gl.MissingBelow(3.3); len(missing) > 0 {
	return fmt.Errorf("this driver lacks %v", missing)
}
gl.ClearColor(0.25, 0.5, 0.75, 1)
gl.Clear(gl.COLOR_BUFFER_BIT)
```

with `import gl "github.com/oozl-ui/opengl"`. With GLFW,
`gl.Init(func(n string) uintptr { return uintptr(glfw.GetProcAddress(n)) })`
resolves through it instead. `gles` is used the same way, with
`gles.MissingBelow(3.0)` asking for OpenGL ES 3.0.

`Init` returns every entry point it did not keep. The binding is generated for
GL 4.6 and most contexts are not, so that list is long and is not an error.
`MissingBelow(v)` lists only what version `v` promises, which is the check a
program wants; `Supported` and `MustSupport` ask about single entry points by
their C name, and `HasExtension` about the context's extensions. Calling an
entry point that was not kept panics naming it.

### Loading, per OS

`DefaultProcAddress` asks the OS's own library:

| | `opengl` | `gles` |
|---|---|---|
| macOS | `OpenGL.framework`, by `dlsym`: macOS has no proc-address call, and stops at GL 4.1 core | ANGLE's `libGLESv2.dylib` and `libEGL.dylib`, where `dlopen` finds them by name |
| Linux, BSDs | `libGL.so.1`, then `glXGetProcAddressARB` | `libGLESv2.so.2`, then `libEGL.so.1`'s `eglGetProcAddress` |
| Windows | `wglGetProcAddress`, then `opengl32.dll`, which exports GL 1.1 and nothing later | ANGLE's `libGLESv2.dll`, then `libEGL.dll`'s `eglGetProcAddress` |

Two of these answer for more than the context has. `glXGetProcAddress` returns
a dispatch stub for any name, and libGL exports the whole API whatever the
context; macOS exports 4.1 to a 2.1 context. That is why `Init` reads
`GL_VERSION` and the extension list and keeps only what they promise. On
Windows, `wglGetProcAddress` reports failure as 1, 2, 3 or -1 as well as 0,
depending on the driver, and none of those is kept. A desktop context made
through EGL needs the windowing library's resolver, which is EGL's.

### Several contexts

The entry points are package state, so they serve one context at a time: each
`Init` replaces what the last one resolved, and `Supported` describes the
context `Init` ran with. Everywhere but Windows an address serves every context
of the same driver. On Windows `wglGetProcAddress` answers for the current
context; Microsoft documents its addresses as shared by the contexts of one
pixel format and promises nothing beyond that, so call `Init` again after making
any new context current, a second one or one recreated after a device loss. No
GL call may be in flight on another goroutine while `Init` runs.

### Shape of the API

- Names drop the `gl` prefix and enums the `GL_` prefix: `glBufferData` is
  `BufferData`, `GL_STATIC_DRAW` is `STATIC_DRAW`. Enums are untyped constants,
  as in go-gl, so `TIMEOUT_IGNORED` keeps all 64 bits.
- A `GLenum` or `GLuint` is `uint32`, a `GLint` or `GLsizei` `int32`, a
  `GLsizeiptr` or `GLintptr` `int`, a `GLboolean` `bool`, a `GLsync` `uintptr`,
  a `GLchar*` `*uint8`, a `void*` `unsafe.Pointer`. A parameter named after a Go
  keyword gets an `x`: `xtype`.
- `Ptr(data)` takes a slice, a pointer or a `uintptr` and does not allocate.
  `Str("name\x00")` uses a string ending in NUL in place; one without is copied.
  `PtrOffset(n)` and the `WithOffset` forms, such as
  `VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, 12, 0)`, take a buffer
  offset as a number.
- `DebugMessageCallback` takes a `DebugProc`. GL never calls Go: a Go function
  GL called would run inside the GL call, where the runtime may move the stack
  that call's arguments are on. Instead GL is left with no callback, so it keeps
  its messages in the context's log, and every call drains the log into the
  `DebugProc` once it returns, on the same thread, before the wrapper returns.
  While none is set that costs a call one load. It is one callback for every
  context.
- `CommandCount`, `EnumCount`, `Version` and `Extensions` say what the package
  was generated from.

### Coming from go-gl

Change the import path, and replace `gl.Init()` with
`gl.Init(gl.DefaultProcAddress)` and a `MissingBelow` check for the version you
need. go-gl's own `gl41core-cube` example builds with those two changes and
nothing else, and draws its cube through GLFW. What differs:

- go-gl's `Init` fails if anything in its version is missing, so its 4.6
  package fails on macOS; this one reports and lets you decide.
- go-gl's `v4.6-core` package has 27 commands and 55 enums that only OpenGL ES
  has, such as `ActiveShaderProgramEXT`, `DebugMessageCallbackKHR` and
  `DEBUG_OUTPUT_KHR`, because its generator ignores the `api` a requirement
  names. No desktop driver has them; they are in `gles`, not here. Neither is
  `InitWithProcAddrFunc`: `Init` takes the resolver.
- Where go-gl panics -- an empty slice to `Ptr`, a string without its NUL to
  `Str`, no strings to `Strs` -- these accept the input.

## Pointer rules

This is not cgo, so cgo's pointer checks do not run. The generated wrappers
keep every pointer argument alive for the length of the call. What they cannot
know about is a pointer GL keeps after the call returns: a client-side vertex
array in OpenGL ES, read at the next draw, or the `userParam` of a debug
callback. Keep what that points to alive, outside the Go heap or pinned with
`runtime.Pinner`, for as long as GL may use it. A `DebugProc` and its
`userParam` are held by the package until replaced.

## Performance

The same GL call made through this binding, go-gl, hand-written cgo and purego's
public API, against one CGL 4.1 core context on an Apple M4 Max. Nanoseconds a
call, median of ten runs, allocations in brackets where there are any. Each is
used as its documentation says.

| call | this | go-gl | cgo | purego `SyscallN` | purego `RegisterFunc` |
|---|---|---|---|---|---|
| `BindBuffer` | 21.6 | 19.0 | 18.7 | 60.7 (1) | 147 (3) |
| `Uniform4f`, four floats | 33.0 | 27.6 | 27.2 | | 204 (6) |
| `GetIntegerv` into a local | 25.8 | 25.5 (1) | 25.7 (1) | 69.6 (2) | 156 (3) |
| `UniformMatrix4fv` | 30.5 | 28.2 | 27.1 | 71.6 (1) | 197 (4) |
| `TexSubImage3D`, one texel | 484 | 486 (1) | 466 | | 1382 (26) |
| `BufferSubData`, 64 bytes | 17602 | 17843 (1) | 18686 | 17846 (1) | 17845 (4) |

What it shows:

- A cheap call costs 3 to 6 ns more than cgo: the fixed argument block, which
  every call zeroes and ccall's trampoline loads whole, and the wrapper's two
  checks, for an unresolved entry point and for a debug callback.
- cgo moves an out-parameter to the heap, so `var v int32;
  GetIntegerv(..., &v)` allocates through go-gl and plain cgo, and go-gl's `Ptr`
  allocates too. Nothing here does, and that call comes out level.
- `SyscallN` cannot pass a float, and cannot make `TexSubImage3D` correctly on
  this machine: it gives every stack argument a slot of its own, where Apple's
  ABI packs the two `GLenum`s into one. `RegisterFunc` gets both right and
  allocates on every call.
- On the last two rows the driver's own work is most of the call.
  `BufferSubData`'s columns are within each other's run-to-run range, and
  `TexSubImage3D` here is level with go-gl and 4% behind plain cgo.

At ten thousand calls a frame the gap to cgo is 30 to 60 µs.

The code is in [`benchmarks`](benchmarks), a module of its own so that go-gl
and cgo stay out of this one's dependencies:

```sh
cd benchmarks
go test -run '^$' -bench . -count 10
```

## Platforms

amd64 and arm64 on Linux, Windows and macOS. A program that also uses
[purego](https://github.com/ebitengine/purego) and is built with `CGO_ENABLED=0`
for Linux or macOS needs `-tags ccall_purego`; see
[ccall](https://github.com/oozl-ui/ccall#beside-purego).

What has run, rather than only built:

- macOS on arm64, and on amd64 under Rosetta: CGL 4.1 core and 2.1 legacy
  contexts, and OpenGL ES 3.0 through ANGLE.
- Linux on arm64 and amd64: Mesa's llvmpipe, GL 4.5 core and OpenGL ES 3.2
  through surfaceless EGL, with `DefaultProcAddress` resolving through libGL and
  `glXGetProcAddressARB`.
- Windows on arm64, under Wine 10 with Mesa behind its WGL: a 4.5 core context
  from `wglCreateContextAttribsARB`, resolved through `wglGetProcAddress`.
- Windows on amd64, on GitHub's runner with Mesa 26.0.3 installed as the
  system's OpenGL driver: a 4.6 core context through Direct3D 12 on WARP, made
  the same way, with github.com/oozl-ui/ccall calling through `syscall.SyscallN`. That
  Mesa has three GL 4.5 commands, `glGetnCompressedTexImage`, `glGetnTexImage`
  and `glGetnUniformdv`, only under their `ARB` names, so `MissingBelow(4.5)`
  lists them there.

CI checks gofmt and staticcheck, vets the six amd64 and arm64 targets above
with `CGO_ENABLED=0`, and runs the tests with cgo and without on GitHub's Linux
amd64 and arm64, macOS arm64 and Windows amd64 runners. Each has a context to
test against, rendered on the CPU:
- **Linux:** Mesa's llvmpipe through surfaceless EGL.
- **macOS:** Apple's software renderer through CGL, and ANGLE on that renderer
  for OpenGL ES.
- **Windows:** Mesa behind `opengl32.dll`, through Direct3D 12 on WARP.

A context test that skips there fails the run. The benchmarks module is vetted
on macOS, not run.

## Regenerating

```sh
go generate ./...                    # regenerate both packages from the vendored gl.xml
go run ./internal/cmd/glgen -fetch   # fetch the latest registry, then regenerate opengl
```

`internal/cmd/glgen`'s tests fail if the checked-in packages are not what the
generator writes. After `-fetch`, update the commit in
`internal/cmd/glgen/gl.xml.NOTICE`. `-profile compatibility` generates the
compatibility profile into another package with `-out` and `-pkg`; it leaves
out the three NVIDIA multicast copies that take more than fifteen arguments.

## License

MIT, see [LICENSE](LICENSE).

`internal/cmd/glgen/gl.xml` is the OpenGL API Registry, Copyright 2013-2026 The
Khronos Group Inc., licensed under the Apache License 2.0 alone, unlike the
Vulkan registry's `Apache-2.0 OR MIT`. It is unmodified; its notice is
[`gl.xml.NOTICE`](internal/cmd/glgen/gl.xml.NOTICE) and the license text
[`gl.xml.LICENSE`](internal/cmd/glgen/gl.xml.LICENSE), beside it.
