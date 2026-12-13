package testutil

import (
	"fmt"
	"github.com/Gumplefik/mediakit-go/internal/readback"
)

type D3DReader readback.D3DReader

func (d *D3DReader) Close() { (*readback.D3DReader)(d).Close() }
func (d *D3DReader) Center(handle uintptr, w, h int, nt bool) ([3]byte, error) {
	return d.Pixel(handle, w, h, nt, w/2, h/2)
}

func (d *D3DReader) Pixel(handle uintptr, w, h int, nt bool, x, y int) ([3]byte, error) {
	var rgb [3]byte
	if x < 0 || x >= w || y < 0 || y >= h {
		return rgb, fmt.Errorf("out-of-bounds pixel %d,%d", x, y)
	}

	err := (*readback.D3DReader)(d).Read(handle, w, h, nt, func(data []byte, pitch int) {
		bgra := data[pitch*y+4*x:]
		rgb = [3]byte{bgra[2], bgra[1], bgra[0]}
	})
	return rgb, err
}
