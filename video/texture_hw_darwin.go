// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/TextureHW.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

import (
	"github.com/Gumplefik/mediakit-go/internal/trace"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// mpvRenderAPITypeOpenGL is MPV_RENDER_API_TYPE_OPENGL (render_gl.h).
const mpvRenderAPITypeOpenGL = "opengl"

// TextureHW ports TextureHW (TextureHW.swift:9-212): mpv renders with OpenGL
// into a ring of three TextureGLContexts on its own CGL context.
type TextureHW struct {
	handle          libmpv.Handle
	updateCallback  func()
	pixelFormat     uintptr // CGLPixelFormatObj
	context         uintptr // CGLContextObj
	textureCache    uintptr // CVOpenGLTextureCache
	renderContext   libmpv.RenderContext
	textureContexts *SwappableObjectManager[*TextureGLContext]

	// port: DispatchQueue.main, which Swift reaches as a global.
	main Dispatcher
	// port: the update callback context; see textureCallbacks.
	callbackID uintptr
}

// TextureHW satisfies ResizableTextureProtocol (TextureHW.swift:9).
var _ ResizableTexture = (*TextureHW)(nil)

// NewTextureHW ports init(handle:updateCallback:) (TextureHW.swift:18-36).
// It runs on the calling thread, which upstream is always the worker.
func NewTextureHW(handle int64, updateCallback func(), main Dispatcher) *TextureHW {
	t := &TextureHW{}
	// TextureHW.swift:18-21, the property initializer.
	t.textureContexts = NewSwappableObjectManager[*TextureGLContext](
		[]*TextureGLContext{},
		true,
	)
	t.main = main

	t.handle = libmpv.Handle(handle)
	t.updateCallback = updateCallback
	t.pixelFormat = createPixelFormat()
	t.context = createContext(t.pixelFormat)
	t.textureCache = createTextureCache(t.context, t.pixelFormat)

	// super.init()

	t.initMPV()
	return t
}

// Close ports deinit (TextureHW.swift:38-49), followed by the release ARC
// does after it.
func (t *TextureHW) Close() {
	t.disposePixelBuffer()
	t.disposeMPV()
	deleteTextureCache(t.textureCache)
	deletePixelFormat(t.pixelFormat)

	// Deleting the context may cause potential RAM or VRAM memory leaks, as it
	// is used in the `deinit` method of the `TextureGLContext`.
	// Potential fix: use a counter, and delete it only when the counter reaches
	// zero
	deleteContext(t.context)

	// port: ARC releases the stored CVOpenGLTextureCache after deinit.
	nat.CFRelease(t.textureCache, "cache")
}

// CopyPixelBuffer ports copyPixelBuffer() (TextureHW.swift:51-58). It returns
// a +1 retained CVPixelBufferRef, or 0.
func (t *TextureHW) CopyPixelBuffer() uintptr {
	// port: ARC; the local is a strong reference from the locked getter
	// until the function returns, so a concurrent resize cannot deinit it.
	textureContext, ok := t.textureContexts.currentRetaining(func(c *TextureGLContext) {
		c.retain()
		if copyPixelBufferHeldHook != nil {
			copyPixelBufferHeldHook(t, c)
		}
	})
	if !ok {
		return 0
	}
	defer textureContext.release()

	// port: Unmanaged.passRetained.
	return nat.CFRetain(textureContext.pixelBuffer, "pb")
}

// copyPixelBufferHeldHook, if set by a test, runs in CopyPixelBuffer right
// after the context is retained, with the manager lock still held. It is nil
// otherwise and has no upstream counterpart.
var copyPixelBufferHeldHook func(t *TextureHW, c *TextureGLContext)

// initMPV ports initMPV() (TextureHW.swift:60-106).
func (t *TextureHW) initMPV() {
	nat.CGLSetCurrentContext(t.context)
	defer func() {
		glCheckError("initMPV")
		nat.CGLSetCurrentContext(0)
	}()

	api := []byte(mpvRenderAPITypeOpenGL + "\x00")
	procAddress := libmpv.OpenGLInitParams{
		GetProcAddress:    getProcAddressCallback(),
		GetProcAddressCtx: 0,
	}

	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{
			Type: libmpv.RenderParamOpenGLInitParams,
			Data: unsafe.Pointer(&procAddress),
		},
		{},
	}

	checkError(
		nat.mpv_render_context_create(&t.renderContext, t.handle, params),
	)
	// port: Swift lets these pointers escape their with... closures; Go
	// keeps the values alive until mpv has read them.
	runtime.KeepAlive(api)
	runtime.KeepAlive(&procAddress)

	// port: Unmanaged.passUnretained(self) becomes an id in
	// textureCallbacks.
	t.callbackID = textureNextCallbackID.Add(1)
	textureCallbacks.Store(t.callbackID, t)
	nat.mpv_render_context_set_update_callback(
		t.renderContext,
		updateCallbackTrampoline(),
		t.callbackID,
	)
}

// disposeMPV ports disposeMPV() (TextureHW.swift:108-117).
func (t *TextureHW) disposeMPV() {
	nat.CGLSetCurrentContext(t.context)
	defer func() {
		glCheckError("disposeMPV")
		nat.CGLSetCurrentContext(0)
	}()

	nat.mpv_render_context_set_update_callback(t.renderContext, 0, 0)
	// port: passUnretained; the id stops resolving to this texture.
	textureCallbacks.Delete(t.callbackID)
	nat.mpv_render_context_free(t.renderContext)
}

// Resize ports resize(_:) (TextureHW.swift:119-126).
func (t *TextureHW) Resize(size Size) {
	if size.Width == 0 || size.Height == 0 {
		return
	}

	log.Printf("TextureGL: resize: %sx%s", cgFloatDescription(size.Width), cgFloatDescription(size.Height))
	t.createPixelBuffer(size)
}

// createPixelBuffer ports createPixelBuffer(_:) (TextureHW.swift:128-151).
func (t *TextureHW) createPixelBuffer(size Size) {
	t.disposePixelBuffer()

	t.textureContexts.Reinit(
		[]*TextureGLContext{
			newTextureGLContext(
				t.context,
				t.textureCache,
				size,
			),
			newTextureGLContext(
				t.context,
				t.textureCache,
				size,
			),
			newTextureGLContext(
				t.context,
				t.textureCache,
				size,
			),
		},
		true,
	)
}

// disposePixelBuffer ports disposePixelBuffer() (TextureHW.swift:153-155).
func (t *TextureHW) disposePixelBuffer() {
	// port: ARC; reinit drops the manager's references to the old contexts,
	// and each deinit runs now unless a copyPixelBuffer still holds it.
	old := t.textureContexts.owned()
	t.textureContexts.Reinit([]*TextureGLContext{}, true)
	for _, c := range old {
		c.release()
	}
}

// Render ports render(_:) (TextureHW.swift:157-191).
func (t *TextureHW) Render(size Size) {
	// port: ARC; the manager's reference moves to this local and back to the
	// manager with pushAsReady, so no retain or release is needed: nothing
	// uses textureContext after pushAsReady (the deferred calls only touch
	// the CGL context and framebuffer 0). TextureSW.Render differs, as its
	// deferred unlock uses the context after pushAsReady.
	textureContext, ok := t.textureContexts.NextAvailable()
	if !ok {
		return
	}

	nat.CGLSetCurrentContext(t.context)
	defer func() {
		glCheckError("render")
		nat.CGLSetCurrentContext(0)
	}()

	nat.glBindFramebuffer(cgl.FRAMEBUFFER, textureContext.frameBuffer)
	defer func() {
		nat.glBindFramebuffer(cgl.FRAMEBUFFER, 0)
	}()

	// port: Swift Int32(...)/Int(...) of a CGFloat traps on non-finite or out-of-range values; Go converts silently.
	fbo := libmpv.OpenGLFBO{
		FBO:            int32(textureContext.frameBuffer),
		W:              int32(size.Width),
		H:              int32(size.Height),
		InternalFormat: 0,
	}

	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamOpenGLFBO, Data: unsafe.Pointer(&fbo)},
		{Type: libmpv.RenderParamInvalid, Data: nil},
	}
	// The return value is ignored, as upstream.
	nat.mpv_render_context_render(t.renderContext, params)
	// port: keeps fbo alive while mpv reads it (withUnsafeMutablePointer).
	runtime.KeepAlive(&fbo)

	nat.glFlush()

	t.textureContexts.PushAsReady(textureContext)
}

// getProcAddress ports TextureHW.getProcAddress (TextureHW.swift:193-211).
// mpv calls it on the thread running mpv_render_context_create. It is not
// traced: mpv's own GL setup is out of scope for the traces.
func getProcAddress(ctx, name uintptr) uintptr {
	symbol := cf.StringCreateWithCStringPtr(
		cf.AllocatorDefault(),
		name,
		cf.StringEncodingASCII,
	)
	// port: the literal "com.apple.opengl" as CFString becomes a created
	// CFString.
	identifierString := cf.StringCreateWithCString("com.apple.opengl", cf.StringEncodingASCII)
	indentifier := cf.BundleGetBundleWithIdentifier(
		identifierString,
	)
	addr := cf.BundleGetFunctionPointerForName(indentifier, symbol)

	// port: ARC releases the two CFStrings after their last use.
	cf.Release(identifierString)
	cf.Release(symbol)

	if addr == 0 {
		log.Printf("Cannot get OpenGL function pointer!")
	}
	return addr
}

var (
	getProcAddressOnce sync.Once
	getProcAddressPtr  uintptr
)

// getProcAddressCallback returns the C function pointer of getProcAddress.
//
// port: Swift passes a closure literal; purego callbacks are never freed, so
// one is made for the process.
func getProcAddressCallback() uintptr {
	getProcAddressOnce.Do(func() {
		getProcAddressPtr = purego.NewCallback(func(ctx, name uintptr) uintptr {
			return getProcAddress(ctx, name)
		})
	})
	return getProcAddressPtr
}

// textureCallbacks maps update callback contexts to their texture.
//
// port: Swift passes Unmanaged.passUnretained(self) as the context and
// unsafeBitCasts it back. Go cannot hand a Go pointer to C, so the context is
// an id; once disposeMPV deletes it, a late lookup does nothing.
var (
	textureCallbacks      sync.Map // uintptr -> updateCallbackTarget
	textureNextCallbackID atomic.Uintptr

	updateCallbackOnce sync.Once
	updateCallbackPtr  uintptr
)

// updateCallbackTarget is a texture whose update callback closure the
// trampoline runs: TextureHW or TextureSW.
type updateCallbackTarget interface {
	mpvUpdateCallback()
}

// mpvUpdateCallback ports the body of the update callback closure
// (TextureHW.swift:98-103), after the unsafeBitCast.
func (that *TextureHW) mpvUpdateCallback() {
	that.main.Async(func() {
		that.updateCallback()
	})
}

// updateCallbackTrampoline returns the C function pointer of the update
// callback closures (TextureHW.swift:98-103, TextureSW.swift:69-74), which
// run on an mpv thread.
//
// port: one purego callback for the process, as for getProcAddress.
func updateCallbackTrampoline() uintptr {
	updateCallbackOnce.Do(func() {
		updateCallbackPtr = purego.NewCallback(func(ctx uintptr) {
			trace.Call("mpv_update_callback")
			v, ok := textureCallbacks.Load(ctx)
			if !ok {
				return
			}
			v.(updateCallbackTarget).mpvUpdateCallback()
		})
	})
	return updateCallbackPtr
}
