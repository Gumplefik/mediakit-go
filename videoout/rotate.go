package videoout

import (
	"math/bits"
	"unsafe"
)

// rotateBGRA copies a w x h BGR0 picture into opaque BGRA, rotated clockwise
// by deg (0, 90, 180 or 270). dst is h x w for 90 and 270. It copies in tiles
// to stay in cache. The supported macOS architectures are little-endian.
func rotateBGRA(dst unsafe.Pointer, dstStride int, src unsafe.Pointer, srcStride, w, h, deg int) {
	px := func(base unsafe.Pointer, stride, x, y int) *uint32 {
		return (*uint32)(unsafe.Add(base, y*stride+x*4))
	}
	const tile = 32
	const opaque = 0xff000000
	switch deg {
	case 90, 270:
		// Traverse source rows in display order. Each group of four rows
		// becomes a contiguous 16-byte write to a destination row.
		if deg == 90 {
			src = unsafe.Add(src, (h-1)*srcStride)
			srcStride = -srcStride
		} else {
			dst = unsafe.Add(dst, (w-1)*dstStride)
			dstStride = -dstStride
		}
		for ty := 0; ty < h; ty += tile {
			end := min(ty+tile, h)
			for tx := 0; tx < w; tx += tile {
				right := min(tx+tile, w)
				y := ty
				for ; y+4 <= end; y += 4 {
					for x := tx; x < right; x++ {
						out := (*[4]uint32)(unsafe.Pointer(px(dst, dstStride, y, x)))
						out[0] = *px(src, srcStride, x, y) | opaque
						out[1] = *px(src, srcStride, x, y+1) | opaque
						out[2] = *px(src, srcStride, x, y+2) | opaque
						out[3] = *px(src, srcStride, x, y+3) | opaque
					}
				}
				for ; y < end; y++ {
					for x := tx; x < right; x++ {
						*px(dst, dstStride, y, x) = *px(src, srcStride, x, y) | opaque
					}
				}
			}
		}
	case 180:
		for y := range h {
			for x := 0; x+1 < w; x += 2 {
				pair := *(*uint64)(unsafe.Pointer(px(src, srcStride, x, y)))
				*(*uint64)(unsafe.Pointer(px(dst, dstStride, w-2-x, h-1-y))) = bits.RotateLeft64(pair, 32) | 0xff000000ff000000
			}
			if w%2 != 0 {
				*px(dst, dstStride, 0, h-1-y) = *px(src, srcStride, w-1, y) | opaque
			}
		}
	default:
		for y := range h {
			if dst == src && dstStride == srcStride {
				// mpv already wrote BGR0 into the destination. Set two
				// alpha bytes at once without touching row padding.
				row := unsafe.Add(dst, y*dstStride)
				pairs := unsafe.Slice((*uint64)(row), w/2)
				for i := range pairs {
					pairs[i] |= 0xff000000ff000000
				}
				if w%2 != 0 {
					*px(dst, dstStride, w-1, y) |= opaque
				}
				continue
			}
			for x := range w {
				*px(dst, dstStride, x, y) = *px(src, srcStride, x, y) | opaque
			}
		}
	}
}

// normRotation reduces a rotation in degrees to 0, 90, 180 or 270; other
// angles (mpv allows any) count as 0.
func normRotation(deg int64) int {
	switch d := ((deg % 360) + 360) % 360; d {
	case 90, 180, 270:
		return int(d)
	}
	return 0
}
