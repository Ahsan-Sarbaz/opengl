package ccall

import (
	"math"
	"runtime"
	"testing"
	"unsafe"
)

// CGImageCreate takes eleven arguments, the last two a bool and an int32, so on
// arm64 they are stack arguments that Apple's ABI packs into one 8-byte slot.
// CoreGraphics reads both back, so the call says whether they arrived.
func TestStackArgsPackLikeC(t *testing.T) {
	const cg = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	space, provider := symIn(t, cg, "CGColorSpaceCreateDeviceRGB"), symIn(t, cg, "CGDataProviderCreateWithData")
	create, release := symIn(t, cg, "CGImageCreate"), symIn(t, cg, "CGImageRelease")
	interp, intent := symIn(t, cg, "CGImageGetShouldInterpolate"), symIn(t, cg, "CGImageGetRenderingIntent")

	pixel := [4]byte{1, 2, 3, 4}
	cs := new(Frame).Call0(space)
	dp := new(Frame).Call4(provider, 0, uintptr(unsafe.Pointer(&pixel[0])), 4, 0)
	const saturation = 4 // kCGRenderingIntentSaturation
	image := func(kinds uint64) (bool, uintptr) {
		f := &Frame{Kinds: kinds}
		img := f.Call11(create, 1, 1, 8, 32, 4, cs, 1, dp, 0, 1, saturation)
		if img == 0 {
			t.Fatal("CGImageCreate returned NULL")
		}
		defer new(Frame).Call1(release, img)
		return new(Frame).Call1(interp, img)&0xff != 0, new(Frame).Call1(intent, img) & 0xffffffff
	}

	if gotInterp, gotIntent := image(Int32<<24 | Int8<<36 | Int32<<40); !gotInterp || gotIntent != saturation {
		t.Errorf("CGImageCreate got shouldInterpolate %v, intent %d; want true, %d", gotInterp, gotIntent, saturation)
	}
	// The same call as 8-byte slots, which is what this package did before it
	// packed: the intent is read from the upper half of the bool's slot.
	if runtime.GOARCH == "arm64" {
		if _, gotIntent := image(0); gotIntent == saturation {
			t.Error("an unpacked call got the intent through; this test no longer tells packing apart")
		}
	}
	runtime.KeepAlive(pixel)
}

// gluLookAt takes nine doubles, so the last is a stack argument on both arm64
// and amd64. It needs a legacy context, which CGL makes with no window; the
// matrix it leaves says whether upZ arrived.
func TestStackFloatReachesC(t *testing.T) {
	const gl = "/System/Library/Frameworks/OpenGL.framework/OpenGL"
	choose, create, current := symIn(t, gl, "CGLChoosePixelFormat"), symIn(t, gl, "CGLCreateContext"), symIn(t, gl, "CGLSetCurrentContext")
	destroy, destroyPF := symIn(t, gl, "CGLDestroyContext"), symIn(t, gl, "CGLDestroyPixelFormat")
	lookAt, loadIdentity, getDoublev := symIn(t, gl, "gluLookAt"), symIn(t, gl, "glLoadIdentity"), symIn(t, gl, "glGetDoublev")

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	attrs := [...]int32{99, 0x1000, 0} // kCGLPFAOpenGLProfile, kCGLOGLPVersion_Legacy
	var pf, ctx uintptr
	var npix int32
	if e := new(Frame).Call3(choose, uintptr(unsafe.Pointer(&attrs[0])), uintptr(unsafe.Pointer(&pf)), uintptr(unsafe.Pointer(&npix))); int32(e) != 0 || pf == 0 {
		t.Skipf("CGLChoosePixelFormat: error %d", int32(e))
	}
	defer new(Frame).Call1(destroyPF, pf)
	if e := new(Frame).Call3(create, pf, 0, uintptr(unsafe.Pointer(&ctx))); int32(e) != 0 {
		t.Skipf("CGLCreateContext: error %d", int32(e))
	}
	defer new(Frame).Call1(destroy, ctx)
	new(Frame).Call1(current, ctx)
	defer new(Frame).Call1(current, 0)

	eye, center, up := [3]float64{1, 2, 3}, [3]float64{4, 6, 3}, [3]float64{0, 0, 1}
	new(Frame).Call0(loadIdentity)
	f := Frame{}
	var args [9]uintptr
	for i, v := range append(append(eye[:], center[:]...), up[:]...) {
		f.Kinds |= Float64 << (4 * i)
		args[i] = F64(v)
	}
	f.Call9(lookAt, args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7], args[8])
	var m [16]float64
	new(Frame).Call2(getDoublev, 0x0BA6, uintptr(unsafe.Pointer(&m[0]))) // GL_MODELVIEW_MATRIX

	// gluLookAt's matrix, column-major: the side, up and back axes, then the
	// eye moved to the origin.
	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	norm := func(a [3]float64) [3]float64 {
		l := math.Sqrt(dot(a, a))
		return [3]float64{a[0] / l, a[1] / l, a[2] / l}
	}
	fw := norm(sub(center, eye))
	s := norm(cross(fw, up))
	u := cross(s, fw)
	want := [16]float64{
		s[0], u[0], -fw[0], 0,
		s[1], u[1], -fw[1], 0,
		s[2], u[2], -fw[2], 0,
		-dot(s, eye), -dot(u, eye), dot(fw, eye), 1,
	}
	for i := range m {
		if math.Abs(m[i]-want[i]) > 1e-5 {
			t.Fatalf("modelview after gluLookAt = %v, want %v", m, want)
		}
	}
}
