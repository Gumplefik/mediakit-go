package videoout

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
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

// errUnsized: the renderer has no buffers yet, as the video's size is not
// known. mpv often publishes the size only after its video output has
// handed over the first frame, and it waits up to 0.2 s for each frame to
// be rendered: so the frame is skipped (renderer.skip) rather than left
// waiting.
var errUnsized = errors.New("videoout: no buffers yet")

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
	// publishes it. errBusy skips a frame and errUnsized asks for skip; any
	// other error is a failure.
	render() error
	// skip has mpv take the current frame without drawing it.
	skip() error
	// setGPU moves rendering to the GPU with this registry ID (HW only).
	setGPU(registryID uint64) error
	// close releases everything; the renderer is not used afterwards.
	close()
}

// skipFrame has mpv take its current frame without drawing it
// (MPV_RENDER_PARAM_SKIP_RENDERING): its timing goes on as if drawn. api
// names the render API, for the error.
func skipFrame(nat *natives, r libmpv.RenderContext, api string) error {
	skip := int32(1)
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamSkipRendering, Data: unsafe.Pointer(&skip)},
		{Type: libmpv.RenderParamInvalid},
	}
	if code := nat.renderRender(r, params); code < 0 {
		return fmt.Errorf("mpv_render_context_render(%s, skip): %s (%d)", api, libmpv.ErrorString(int(code)), code)
	}
	return nil
}
