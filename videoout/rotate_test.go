package videoout

import (
	"testing"
	"unsafe"
)

func TestOpaqueInPlace(t *testing.T) {
	pixels := []uint32{1, 2, 3, 0, 4, 5, 6, 0}
	base := unsafe.Pointer(&pixels[0])
	rotateBGRA(base, 16, base, 16, 3, 2, 0)
	want := [8]uint32{0xff000001, 0xff000002, 0xff000003, 0, 0xff000004, 0xff000005, 0xff000006, 0}
	if [8]uint32(pixels) != want {
		t.Fatalf("in-place BGRA = %#x, want %#x", pixels, want)
	}
}

func TestRotateBGRA(t *testing.T) {
	for _, sz := range [][2]int{{1, 1}, {2, 3}, {5, 4}, {31, 32}, {32, 33}, {33, 70}, {65, 67}, {64, 48}} {
		w, h := sz[0], sz[1]
		const pad = 3 // stride padding, in pixels
		src := make([]uint32, (w+pad)*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				src[y*(w+pad)+x] = uint32(y<<16|x) | uint32(x+y)<<24
			}
		}
		for _, deg := range []int{0, 90, 180, 270} {
			dw, dh := w, h
			if deg == 90 || deg == 270 {
				dw, dh = h, w
			}
			dst := make([]uint32, (dw+pad)*dh)
			rotateBGRA(unsafe.Pointer(&dst[0]), (dw+pad)*4, unsafe.Pointer(&src[0]), (w+pad)*4, w, h, deg)
			for y := 0; y < dh; y++ {
				for x := 0; x < dw; x++ {
					var sx, sy int
					switch deg {
					case 0:
						sx, sy = x, y
					case 90: // clockwise: the top row becomes the right column
						sx, sy = y, h-1-x
					case 180:
						sx, sy = w-1-x, h-1-y
					case 270:
						sx, sy = w-1-y, x
					}
					if got, want := dst[y*(dw+pad)+x], 0xff000000|uint32(sy<<16|sx); got != want {
						t.Fatalf("%dx%d rotated %d: dst(%d,%d) = %#x, want %#x", w, h, deg, x, y, got, want)
					}
				}
				// The padding is left alone.
				for x := dw; x < dw+pad; x++ {
					if dst[y*(dw+pad)+x] != 0 {
						t.Fatalf("%dx%d rotated %d wrote padding", w, h, deg)
					}
				}
			}
		}
	}
}

// The source's top-left pixel moves to the top-right corner for clockwise 90.
func TestRotateBGRAQuadrants(t *testing.T) {
	src := []uint32{1, 2, 3, 4} // 2x2: 1 2 / 3 4
	dst := make([]uint32, 4)
	rotateBGRA(unsafe.Pointer(&dst[0]), 8, unsafe.Pointer(&src[0]), 8, 2, 2, 90)
	if want := [4]uint32{0xff000003, 0xff000001, 0xff000004, 0xff000002}; [4]uint32(dst) != want {
		t.Errorf("90: %v, want %v", dst, want)
	}
	rotateBGRA(unsafe.Pointer(&dst[0]), 8, unsafe.Pointer(&src[0]), 8, 2, 2, 270)
	if want := [4]uint32{0xff000002, 0xff000004, 0xff000001, 0xff000003}; [4]uint32(dst) != want {
		t.Errorf("270: %v, want %v", dst, want)
	}
}

func TestNormRotation(t *testing.T) {
	for in, want := range map[int64]int{0: 0, 90: 90, 180: 180, 270: 270, 360: 0, -90: 270, 450: 90, 45: 0} {
		if got := normRotation(in); got != want {
			t.Errorf("normRotation(%d) = %d, want %d", in, got, want)
		}
	}
}

func BenchmarkRotate1080p(b *testing.B) {
	w, h := 1920, 1080
	src := make([]byte, w*h*4)
	dst := make([]byte, w*h*4)
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		rotateBGRA(unsafe.Pointer(&dst[0]), h*4, unsafe.Pointer(&src[0]), w*4, w, h, 90)
	}
}
