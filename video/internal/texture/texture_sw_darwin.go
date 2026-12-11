// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/TextureSW.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package texture

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/exitctl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/mpvhelpers"
)

// mpvRenderAPITypeSW is MPV_RENDER_API_TYPE_SW (render.h).
const mpvRenderAPITypeSW = "sw"

// TextureSW ports TextureSW (TextureSW.swift:15-154): mpv's software
// renderer draws into a ring of three TextureSWContext pixel buffers.
type TextureSW struct {
	initialization  exitctl.Initialization
	handle          libmpv.Handle
	updateCallback  func()
	renderContext   libmpv.RenderContext
	textureContexts *SwappableObjectManager[*TextureSWContext]

	// port: explicit Close can run before the queued initialization.
	initMu sync.Mutex
	closed bool

	// port: DispatchQueue.main, which Swift reaches as a global.
	main dispatch.Dispatcher
	// port: the update callback context; see textureCallbacks.
	callbackID uintptr
}

// TextureSW satisfies ResizableTextureProtocol (TextureSW.swift:15).
var _ ResizableTexture = (*TextureSW)(nil)

// NewTextureSW ports init(handle:updateCallback:) (TextureSW.swift:26-38).
// The render context is created later, by initMPV on main.
// Before calling Render, wait for successful initialization (for example,
// with a dispatcher barrier called from outside its queue).
func NewTextureSW(handle int64, updateCallback func(), main dispatch.Dispatcher) *TextureSW {
	t := &TextureSW{initialization: exitctl.NewInitialization()}
	// TextureSW.swift:21-24, the property initializer.
	t.textureContexts = NewSwappableObjectManager[*TextureSWContext](
		[]*TextureSWContext{},
		true,
	)
	t.main = main

	t.handle = libmpv.Handle(handle)
	t.updateCallback = updateCallback

	// super.init()

	t.main.Async(t.initialize)
	return t
}

func (t *TextureSW) initialize() {
	t.initMu.Lock()
	if t.closed {
		t.initMu.Unlock()
		t.initialization.Finish(errors.New("software texture closed before initialization"))
		return
	}
	err := t.initMPV()
	t.initMu.Unlock()

	if err != nil {
		// port: run the exit handler away from the dispatcher so a
		// non-terminating handler cannot strand other textures.
		exitctl.NotifyInitializationFailure(err, t.initialization.Finish)
		return
	}
	t.initialization.Finish(nil)
}

// Close ports deinit (TextureSW.swift:40-43).
// port: Close can cancel queued initialization even from the dispatcher.
// As with Swift deinit, no Resize or Render call may still be in progress.
func (t *TextureSW) Close() {
	t.initMu.Lock()
	defer t.initMu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	t.disposePixelBuffer()
	if t.renderContext != 0 {
		t.disposeMPV()
	}
}

// CopyPixelBuffer ports copyPixelBuffer() (TextureSW.swift:45-52). It returns
// a +1 retained CVPixelBufferRef, or 0.
func (t *TextureSW) CopyPixelBuffer() uintptr {
	// port: ARC; the local is a strong reference from the locked getter
	// until the function returns, so a concurrent resize cannot deinit it.
	textureContext, ok := t.textureContexts.currentRetaining(func(c *TextureSWContext) {
		c.retain()
		if textureSWCopyPixelBufferHeldHook != nil {
			textureSWCopyPixelBufferHeldHook(t, c)
		}
	})
	if !ok {
		return 0
	}
	defer textureContext.release()

	// port: Unmanaged.passRetained.
	return nat.CFRetain(textureContext.pixelBuffer, "pb")
}

// textureSWCopyPixelBufferHeldHook, if set by a test, runs in CopyPixelBuffer
// right after the context is retained, with the manager lock still held. It
// is nil otherwise and has no upstream counterpart.
var textureSWCopyPixelBufferHeldHook func(t *TextureSW, c *TextureSWContext)

// initMPV ports initMPV() (TextureSW.swift:54-77).
func (t *TextureSW) initMPV() error {
	api := []byte(mpvRenderAPITypeSW + "\x00")
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{Type: libmpv.RenderParamInvalid, Data: nil},
	}

	status := nat.mpv_render_context_create(&t.renderContext, t.handle, params)
	// port: keeps the string alive until mpv has read it.
	runtime.KeepAlive(api)
	if err := mpvhelpers.CheckError(status); err != nil {
		return fmt.Errorf("create software render context: %w", err)
	}

	// port: Unmanaged.passUnretained(self) becomes an id in textureCallbacks,
	// stored before mpv can call the callback.
	t.callbackID = textureNextCallbackID.Add(1)
	textureCallbacks.Store(t.callbackID, t)
	nat.mpv_render_context_set_update_callback(
		t.renderContext,
		updateCallbackTrampoline(),
		t.callbackID,
	)
	return nil
}

// mpvUpdateCallback ports the body of the update callback closure
// (TextureSW.swift:69-74), after the unsafeBitCast.
func (that *TextureSW) mpvUpdateCallback() {
	that.main.Async(func() {
		that.updateCallback()
	})
}

// disposeMPV ports disposeMPV() (TextureSW.swift:79-82).
func (t *TextureSW) disposeMPV() {
	nat.mpv_render_context_set_update_callback(t.renderContext, 0, 0)
	// port: passUnretained; the id stops resolving to this texture.
	textureCallbacks.Delete(t.callbackID)
	nat.mpv_render_context_free(t.renderContext)
}

// Resize ports resize(_:) (TextureSW.swift:84-91).
func (t *TextureSW) Resize(size geom.Size) {
	if size.Width == 0 || size.Height == 0 {
		return
	}

	log.Printf("TextureSW: resize: %sx%s", geom.CGFloatDescription(size.Width), geom.CGFloatDescription(size.Height))
	t.createPixelBuffer(size)
}

// createPixelBuffer ports createPixelBuffer(_:) (TextureSW.swift:93-104).
func (t *TextureSW) createPixelBuffer(size geom.Size) {
	t.disposePixelBuffer()

	t.textureContexts.Reinit(
		[]*TextureSWContext{
			newTextureSWContext(size),
			newTextureSWContext(size),
			newTextureSWContext(size),
		},
		true,
	)
}

// disposePixelBuffer ports disposePixelBuffer() (TextureSW.swift:106-108).
func (t *TextureSW) disposePixelBuffer() {
	// port: ARC; reinit drops the manager's references to the old contexts,
	// and each deinit runs now unless a copyPixelBuffer still holds it.
	old := t.textureContexts.owned()
	t.textureContexts.Reinit([]*TextureSWContext{}, true)
	for _, c := range old {
		c.release()
	}
}

// Render ports render(_:) (TextureSW.swift:110-153). Like upstream, it does
// not check that initMPV has run: before that, renderContext is 0 (nil) and
// is passed to mpv_render_context_render as is.
func (t *TextureSW) Render(size geom.Size) {
	textureContext, ok := t.textureContexts.NextAvailable()
	if !ok {
		return
	}
	// port: ARC; this local holds the reference NextAvailable moved out of
	// the manager until the function returns. Unlike TextureHW.Render, the
	// context is used after pushAsReady (the deferred unlock of its pixel
	// buffer), so the manager takes its own reference there and this one is
	// released after the unlock.
	defer textureContext.release()

	nat.CVPixelBufferLockBaseAddress(
		textureContext.pixelBuffer,
		0,
	)
	defer func() {
		nat.CVPixelBufferUnlockBaseAddress(
			textureContext.pixelBuffer,
			0,
		)
	}()

	// port: Swift Int32(...)/Int(...) of a CGFloat traps on non-finite or out-of-range values; Go converts silently.
	ssize := [2]int32{int32(size.Width), int32(size.Height)}
	format := "bgr0"
	// port: Swift's Int pitch is mpv's size_t stride.
	pitch := uintptr(nat.CVPixelBufferGetBytesPerRow(textureContext.pixelBuffer))
	buffer := nat.CVPixelBufferGetBaseAddress(textureContext.pixelBuffer)

	// pointers
	ssizePtr := unsafe.Pointer(&ssize[0])
	// port: (format as NSString).utf8String, a NUL-terminated copy.
	formatBytes := []byte(format + "\x00")
	formatPtr := unsafe.Pointer(&formatBytes[0])
	pitchPtr := unsafe.Pointer(&pitch)
	// port: `buffer!` crashes on nil.
	if buffer == nil {
		panic(exitctl.ForceUnwrapPanic)
	}
	bufferPtr := buffer

	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamSWSize, Data: ssizePtr},
		{Type: libmpv.RenderParamSWFormat, Data: formatPtr},
		{Type: libmpv.RenderParamSWStride, Data: pitchPtr},
		{Type: libmpv.RenderParamSWPointer, Data: bufferPtr},
		{Type: libmpv.RenderParamInvalid, Data: nil},
	}

	// The return value is ignored, as upstream.
	nat.mpv_render_context_render(t.renderContext, params)
	// port: Swift lets these pointers escape their with... closures; Go
	// keeps the values alive until mpv has read them.
	runtime.KeepAlive(&ssize)
	runtime.KeepAlive(formatBytes)
	runtime.KeepAlive(&pitch)

	// port: ARC; the manager takes its own strong reference, as this local
	// keeps its one until after the deferred unlock.
	textureContext.retain()
	t.textureContexts.PushAsReady(textureContext)
}

// SWInitializationResult reports, without blocking, whether t's queued
// initialization has finished and its error. VideoOutput uses it on main.
func SWInitializationResult(t *TextureSW) (done bool, err error) {
	return t.initialization.Result()
}

// WaitSWInitialization blocks until t's queued initialization has finished
// and returns its error. Call it from outside main.
func WaitSWInitialization(t *TextureSW) error {
	return t.initialization.Wait()
}
