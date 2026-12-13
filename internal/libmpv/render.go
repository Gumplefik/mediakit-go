package libmpv

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	mpvRenderContextCreate     func(res unsafe.Pointer, h uintptr, params unsafe.Pointer) int32
	mpvRenderSetUpdateCallback func(ctx uintptr, cb uintptr, cx uintptr)
	mpvRenderUpdate            func(ctx uintptr) uint64
	mpvRenderRender            func(ctx uintptr, params unsafe.Pointer) int32
	mpvRenderFree              func(ctx uintptr)
)

// UpdateFrame is the Update flag meaning a new frame is ready to render.
const UpdateFrame = 1

// mpv_render_param_type values used here.
const (
	renderParamAPIType  = 1
	renderParamSWSize   = 17
	renderParamSWFormat = 18
	renderParamSWStride = 19
	renderParamSWPtr    = 20
)

// cRenderParam is mpv_render_param on 64-bit targets.
type cRenderParam struct {
	typ  int32
	data unsafe.Pointer
}

// RenderContext is an mpv_render_context using the software renderer.
type RenderContext uintptr

// NewSWRender creates a software render context on h. h must be initialized
// with vo=libmpv.
func (h Handle) NewSWRender() (RenderContext, error) {
	api := append([]byte("sw"), 0)
	params := []cRenderParam{
		{typ: renderParamAPIType, data: unsafe.Pointer(&api[0])},
		{},
	}
	var ctx uintptr
	code := mpvRenderContextCreate(unsafe.Pointer(&ctx), uintptr(h), unsafe.Pointer(&params[0]))
	runtime.KeepAlive(api)
	runtime.KeepAlive(params)
	if err := check("render context create", code); err != nil {
		return 0, err
	}
	return RenderContext(ctx), nil
}

var (
	updateFuncs  sync.Map // RenderContext -> func()
	updateCbOnce sync.Once
	updateCb     uintptr
)

// SetUpdateFunc sets f to be called, from an mpv thread, when Update may have
// something new. f must not call back into libmpv. A nil f clears it.
func (r RenderContext) SetUpdateFunc(f func()) {
	if f == nil {
		mpvRenderSetUpdateCallback(uintptr(r), 0, 0)
		updateFuncs.Delete(r)
		return
	}
	// purego callbacks are never freed, so a single one serves all contexts.
	updateCbOnce.Do(func() {
		updateCb = purego.NewCallback(func(cx uintptr) uintptr {
			if f, ok := updateFuncs.Load(RenderContext(cx)); ok {
				f.(func())()
			}
			return 0 // Windows callbacks require a uintptr result.
		})
	})
	updateFuncs.Store(r, f)
	mpvRenderSetUpdateCallback(uintptr(r), updateCb, uintptr(r))
}

// Update returns the mpv_render_update_flag bits; test against UpdateFrame.
func (r RenderContext) Update() uint64 { return mpvRenderUpdate(uintptr(r)) }

// RenderSW draws the current frame into ptr, a w*h surface with the given row
// stride in bytes and mpv pixel format name (for example "rgb0").
func (r RenderContext) RenderSW(w, h, stride int, format string, ptr unsafe.Pointer) error {
	size := [2]int32{int32(w), int32(h)}
	f := append([]byte(format), 0)
	st := uintptr(stride)
	params := []cRenderParam{
		{typ: renderParamSWSize, data: unsafe.Pointer(&size[0])},
		{typ: renderParamSWFormat, data: unsafe.Pointer(&f[0])},
		{typ: renderParamSWStride, data: unsafe.Pointer(&st)},
		{typ: renderParamSWPtr, data: ptr},
		{},
	}
	code := mpvRenderRender(uintptr(r), unsafe.Pointer(&params[0]))
	runtime.KeepAlive(size)
	runtime.KeepAlive(f)
	runtime.KeepAlive(&st)
	runtime.KeepAlive(params)
	if code < 0 {
		return fmt.Errorf("mpv render: %s (%d)", ErrorString(int(code)), code)
	}
	return nil
}

// Free destroys the context. Free it before the Handle it came from.
func (r RenderContext) Free() {
	updateFuncs.Delete(r)
	mpvRenderFree(uintptr(r))
}
