package videoout

import "github.com/Gumplefik/mediakit-go/internal/readback"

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
		if err := r.gpu.Read(f.Handle, f.Width, f.Height, true, convert); err != nil {
			return nil, err
		}
	}
	return dst, nil
}
