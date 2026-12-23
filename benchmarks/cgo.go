//go:build darwin

// Package benchmarks compares this binding against go-gl, hand-written cgo and
// purego's public API, on a real driver.
//
// It is its own module so that go-gl, and cgo, stay out of the binding's
// dependencies. See bench_test.go for how to run it.
package benchmarks

// Hand-written cgo: the cheapest way cgo can call a GL function pointer, with
// typed pointers so cgo skips its runtime pointer check. The floor.

/*
#include <stdint.h>

typedef void (*bindBufferFn)(uint32_t, uint32_t);
typedef void (*uniform4fFn)(int32_t, float, float, float, float);
typedef void (*getIntegervFn)(uint32_t, int32_t*);
typedef void (*bufferSubDataFn)(uint32_t, intptr_t, intptr_t, const float*);
typedef void (*uniformMatrix4fvFn)(int32_t, int32_t, unsigned char, const float*);
typedef void (*texSubImage3DFn)(uint32_t, int32_t, int32_t, int32_t, int32_t, int32_t, int32_t, int32_t, uint32_t, uint32_t, const unsigned char*);

static void bench_bind_buffer(uintptr_t fn, uint32_t target, uint32_t buf) { ((bindBufferFn)fn)(target, buf); }
static void bench_uniform4f(uintptr_t fn, int32_t loc, float a, float b, float c, float d) { ((uniform4fFn)fn)(loc, a, b, c, d); }
static void bench_get_integerv(uintptr_t fn, uint32_t pname, int32_t* out) { ((getIntegervFn)fn)(pname, out); }
static void bench_buffer_sub_data(uintptr_t fn, uint32_t target, intptr_t off, intptr_t size, const float* data) { ((bufferSubDataFn)fn)(target, off, size, data); }
static void bench_uniform_matrix4fv(uintptr_t fn, int32_t loc, int32_t n, unsigned char t, const float* m) { ((uniformMatrix4fvFn)fn)(loc, n, t, m); }
static void bench_tex_sub_image3d(uintptr_t fn, uint32_t target, int32_t level, int32_t x, int32_t y, int32_t z, int32_t w, int32_t h, int32_t d, uint32_t format, uint32_t type, const unsigned char* px) {
	((texSubImage3DFn)fn)(target, level, x, y, z, w, h, d, format, type, px);
}
*/
import "C"

func cgoBindBuffer(fn uintptr, target, buf uint32) {
	C.bench_bind_buffer(C.uintptr_t(fn), C.uint32_t(target), C.uint32_t(buf))
}

func cgoUniform4f(fn uintptr, loc int32, a, b, c, d float32) {
	C.bench_uniform4f(C.uintptr_t(fn), C.int32_t(loc), C.float(a), C.float(b), C.float(c), C.float(d))
}

func cgoGetIntegerv(fn uintptr, pname uint32, out *int32) {
	C.bench_get_integerv(C.uintptr_t(fn), C.uint32_t(pname), (*C.int32_t)(out))
}

func cgoBufferSubData(fn uintptr, target uint32, off, size int, data *float32) {
	C.bench_buffer_sub_data(C.uintptr_t(fn), C.uint32_t(target), C.intptr_t(off), C.intptr_t(size), (*C.float)(data))
}

func cgoUniformMatrix4fv(fn uintptr, loc, n int32, transpose bool, m *float32) {
	t := C.uchar(0)
	if transpose {
		t = 1
	}
	C.bench_uniform_matrix4fv(C.uintptr_t(fn), C.int32_t(loc), C.int32_t(n), t, (*C.float)(m))
}

func cgoTexSubImage3D(fn uintptr, target uint32, level, x, y, z, w, h, d int32, format, typ uint32, px *byte) {
	C.bench_tex_sub_image3d(C.uintptr_t(fn), C.uint32_t(target), C.int32_t(level), C.int32_t(x), C.int32_t(y), C.int32_t(z),
		C.int32_t(w), C.int32_t(h), C.int32_t(d), C.uint32_t(format), C.uint32_t(typ), (*C.uchar)(px))
}
