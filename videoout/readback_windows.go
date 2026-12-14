package videoout

import "github.com/Gumplefik/mediakit-go/internal/readback"

// ErrReadBusy reports temporary contention with another reader.
var ErrReadBusy = readback.ErrBusy

// FrameReader converts leased frames for CPU drawing and captures.
// Serialize calls and Close after the last read.
type FrameReader struct{ gpu readback.D3DReader }

func (r *FrameReader) Close() {
	r.gpu.Close()
	r.gpu = readback.D3DReader{}
}

// RGBA reuses dst when possible. Keep f leased until RGBA returns.
func (r *FrameReader) RGBA(f *WindowsFrame, dst []byte) ([]byte, error) {
	n := 4 * f.Width * f.Height
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	convert := func(data []byte, pitch int) {
		for y := range f.Height {
			row := data[y*pitch:][:4*f.Width]
			out := dst[y*4*f.Width:][:4*f.Width]
			for i := 0; i < len(row); i += 4 {
				out[i], out[i+1], out[i+2], out[i+3] = row[i+2], row[i+1], row[i], 255
			}
		}
	}
	if f.Handle == 0 {
		convert(f.BGRA, 4*f.Width)
	} else {
		if r.gpu.LUID != f.AdapterLUID {
			r.Close()
			r.gpu.LUID = f.AdapterLUID
		}
		// Retry once with a fresh device, including after removal on the same LUID.
		for attempt := 0; ; attempt++ {
			err := r.gpu.Read(f.Handle, f.Width, f.Height, true, convert)
			if err == nil {
				break
			}
			if err == ErrReadBusy {
				return nil, err
			}
			r.Close()
			if attempt != 0 {
				return nil, err
			}
			r.gpu.LUID = f.AdapterLUID
		}
	}
	return dst, nil
}
