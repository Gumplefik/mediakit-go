package videoout

import "unsafe"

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
	case 90:
		// dst (x, y) = src (y, h-1-x); dst is h wide.
		for ty := 0; ty < h; ty += tile {
			for tx := 0; tx < w; tx += tile {
				for sy := ty; sy < min(ty+tile, h); sy++ {
					for sx := tx; sx < min(tx+tile, w); sx++ {
						*px(dst, dstStride, h-1-sy, sx) = *px(src, srcStride, sx, sy) | opaque
					}
				}
			}
		}
	case 180:
		for sy := 0; sy < h; sy++ {
			for sx := 0; sx < w; sx++ {
				*px(dst, dstStride, w-1-sx, h-1-sy) = *px(src, srcStride, sx, sy) | opaque
			}
		}
	case 270:
		// dst (x, y) = src (w-1-y, x); dst is h wide.
		for ty := 0; ty < h; ty += tile {
			for tx := 0; tx < w; tx += tile {
				for sy := ty; sy < min(ty+tile, h); sy++ {
					for sx := tx; sx < min(tx+tile, w); sx++ {
						*px(dst, dstStride, sy, w-1-sx) = *px(src, srcStride, sx, sy) | opaque
					}
				}
			}
		}
	default:
		for y := range h {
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
