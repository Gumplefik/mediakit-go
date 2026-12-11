package videoout

import (
	"errors"
	"sync"
)

// frames holds the published frame: the pixel buffer CopyPixelBuffer hands
// out. It keeps a reference of its own, so the frame stays valid after the
// renderer that drew it resized, fell back or closed.
type frames struct {
	nat  *natives
	mu   sync.Mutex
	pb   uintptr
	w, h int
	n    uint64 // frames published
}

// publish makes pb the current frame.
func (f *frames) publish(pb uintptr, w, h int) {
	f.nat.retain(pb)
	f.mu.Lock()
	old := f.pb
	f.pb = pb
	f.w, f.h = w, h
	f.n++
	f.mu.Unlock()
	if old != 0 {
		f.nat.release(old)
	}
}

func (f *frames) size() (w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h
}

// copy returns the current frame +1 retained, or 0.
func (f *frames) copy() uintptr {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pb == 0 {
		return 0
	}
	return f.nat.retain(f.pb)
}

// count returns how many frames were published.
func (f *frames) count() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

// clear drops the current frame.
func (f *frames) clear() {
	f.mu.Lock()
	old := f.pb
	f.pb = 0
	f.w, f.h = 0, 0
	f.mu.Unlock()
	if old != 0 {
		f.nat.release(old)
	}
}

// errBusy: every buffer is still published or held by a consumer, so the
// frame is skipped. It is not a render failure.
var errBusy = errors.New("videoout: all buffers in use")

// buffersPerSize is how many pixel buffers a renderer draws into in turn:
// one published, one a consumer may still hold, one to draw.
const buffersPerSize = 3

// free reports whether nobody but the renderer holds pb: base is pb's
// retain count right after the renderer made it.
func free(nat *natives, pb uintptr, base int) bool {
	return nat.retainCount(pb) <= base
}

// renderer is one path's renderer. Every method runs on the render thread.
type renderer interface {
	path() Path
	// update checks whether mpv has a new frame to draw.
	update() (bool, error)
	// resize makes buffers of w x h, the displayed size; rot is the
	// clockwise rotation the SW path applies itself (the HW path's OpenGL
	// renderer rotates and gets 0).
	resize(w, h, rot int) error
	// render draws the current video frame into a free buffer and
	// publishes it. errBusy skips a frame; any other error is a failure.
	render() error
	// setGPU moves rendering to the GPU with this registry ID (HW only).
	setGPU(registryID uint64) error
	// close releases everything; the renderer is not used afterwards.
	close()
}
