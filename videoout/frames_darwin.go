package videoout

import (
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

// free reports whether nobody but the renderer holds pb: base is pb's
// retain count right after the renderer made it.
func free(nat *natives, pb uintptr, base int) bool {
	return nat.retainCount(pb) <= base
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

func newFrames(nat *natives) *frames { return &frames{nat: nat} }
