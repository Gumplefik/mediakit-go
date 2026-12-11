package testutil

import (
	"testing"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cv"
)

// CentrePixel locks pb read-only and returns its centre BGRA pixel and size.
func CentrePixel(t *testing.T, pb uintptr) (px [4]byte, w, h uint) {
	t.Helper()
	const readOnly = 1 // kCVPixelBufferLock_ReadOnly
	if c := cv.PixelBufferLockBaseAddress(pb, readOnly); c != 0 {
		t.Fatalf("CVPixelBufferLockBaseAddress = %d", c)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	w, h = cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
	stride := cv.PixelBufferGetBytesPerRow(pb)
	base := cv.PixelBufferGetBaseAddress(pb)
	p := unsafe.Slice((*byte)(base), stride*h)[(h/2)*stride+(w/2)*4:][:4]
	copy(px[:], p)
	return px, w, h
}
