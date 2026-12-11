package videoout

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// natives is every native call the renderers make. Production uses
// realNatives; tests wrap it to inject failures and to count what is created
// and released (natives_test.go). Calls that do not create or release
// anything and cannot fail usefully are still listed, so a renderer has one
// place it talks to the system.
type natives struct {
	// CGL. Codes are CGLError values, 0 for success.
	choosePixelFormat  func(attrs []int32) (pix uintptr, code int32)
	releasePixelFormat func(pix uintptr)
	createContext      func(pix uintptr) (ctx uintptr, code int32)
	releaseContext     func(ctx uintptr)
	setCurrentContext  func(ctx uintptr) int32
	// virtualScreens returns the renderer ID of each virtual screen of pix.
	virtualScreens   func(pix uintptr) []int32
	setVirtualScreen func(ctx uintptr, vs int32) int32
	// currentRenderer is CGLGetParameter(kCGLCPCurrentRendererID).
	currentRenderer func(ctx uintptr) int32
	// renderers lists every renderer CGL knows of.
	renderers  func() []rendererInfo
	glRenderer func() string // GL_RENDERER of the current context

	// OpenGL, on the current context.
	genRenderbuffer         func() uint32
	deleteRenderbuffer      func(name uint32)
	bindRenderbuffer        func(name uint32)
	renderbufferStorage     func(format uint32, w, h int32)
	genFramebuffer          func() uint32
	deleteFramebuffer       func(name uint32)
	bindFramebuffer         func(name uint32)
	framebufferTexture      func(texture uint32)
	framebufferRenderbuffer func(rb uint32)
	checkFramebufferStatus  func() uint32
	bindTexture             func(name uint32)
	texParameteri           func(pname uint32, v int32)
	viewport                func(w, h int32)
	getError                func() uint32
	flush                   func()
	fenceSync               func() uintptr
	clientWaitSync          func(sync uintptr, timeoutNanos uint64) uint32
	deleteSync              func(sync uintptr)

	// CoreFoundation and CoreVideo. Codes are CVReturn values.
	createPixelBuffer  func(w, h int) (pb uintptr, code int32)
	retain             func(o uintptr) uintptr
	release            func(o uintptr)
	retainCount        func(o uintptr) int
	createTextureCache func(ctx, pix uintptr) (cache uintptr, code int32)
	createTexture      func(cache, pb uintptr) (tex uintptr, code int32)
	flushTextureCache  func(cache uintptr)
	textureName        func(tex uintptr) uint32
	lockBase           func(pb uintptr) int32
	unlockBase         func(pb uintptr) int32
	baseAddress        func(pb uintptr) unsafe.Pointer
	bytesPerRow        func(pb uintptr) int

	// mpv's render API. Codes are mpv error codes.
	renderCreate    func(h libmpv.Handle, params []libmpv.RenderParam) (libmpv.RenderContext, int32)
	renderSetUpdate func(r libmpv.RenderContext, cb, ctx uintptr)
	renderUpdate    func(r libmpv.RenderContext) uint64
	renderRender    func(r libmpv.RenderContext, params []libmpv.RenderParam) int32
	renderFree      func(r libmpv.RenderContext)
}

// rendererInfo describes one CGL renderer.
type rendererInfo struct {
	ID          int32
	RegistryID  uint64
	Accelerated bool
	Online      bool
}

// loadNatives binds the frameworks and libmpv. LoadLibMPV (or a host's load
// of the same library) must have succeeded for libmpv; loading it here with
// no paths would pick the default search, so videoout only checks it.
func loadNatives() error {
	if _, ok := libmpv.Loaded(); !ok {
		return errors.New("videoout: libmpv is not loaded; call video.LoadLibMPV first")
	}
	for _, load := range []func() error{cf.Load, cgl.LoadSync, cv.Load} {
		if err := load(); err != nil {
			return fmt.Errorf("videoout: %w", err)
		}
	}
	return nil
}

func realNatives() *natives {
	return &natives{
		choosePixelFormat: func(attrs []int32) (uintptr, int32) {
			var pix uintptr
			var n int32
			code := cgl.ChoosePixelFormat(&attrs[0], &pix, &n)
			return pix, code
		},
		releasePixelFormat: cgl.ReleasePixelFormat,
		createContext: func(pix uintptr) (uintptr, int32) {
			var ctx uintptr
			code := cgl.CreateContext(pix, 0, &ctx)
			return ctx, code
		},
		releaseContext:    cgl.ReleaseContext,
		setCurrentContext: cgl.SetCurrentContext,
		virtualScreens: func(pix uintptr) []int32 {
			var n int32
			if cgl.DescribePixelFormat(pix, 0, cgl.PFAVirtualScreenCount, &n) != 0 {
				return nil
			}
			ids := make([]int32, n)
			for i := range ids {
				cgl.DescribePixelFormat(pix, int32(i), cgl.PFARendererID, &ids[i])
			}
			return ids
		},
		setVirtualScreen: cgl.SetVirtualScreen,
		currentRenderer: func(ctx uintptr) int32 {
			var id int32
			cgl.GetParameter(ctx, cgl.CPCurrentRendererID, &id)
			return id
		},
		renderers: func() []rendererInfo {
			var info uintptr
			var n int32
			if cgl.QueryRendererInfo(0xFFFFFFFF, &info, &n) != 0 {
				return nil
			}
			defer cgl.DestroyRendererInfo(info)
			out := make([]rendererInfo, 0, n)
			for i := int32(0); i < n; i++ {
				var id, lo, hi, acc, on int32
				cgl.DescribeRenderer(info, i, cgl.RPRendererID, &id)
				cgl.DescribeRenderer(info, i, cgl.RPRegistryIDLow, &lo)
				cgl.DescribeRenderer(info, i, cgl.RPRegistryIDHigh, &hi)
				cgl.DescribeRenderer(info, i, cgl.RPAccelerated, &acc)
				cgl.DescribeRenderer(info, i, cgl.RPOnline, &on)
				out = append(out, rendererInfo{
					ID:          id,
					RegistryID:  uint64(uint32(hi))<<32 | uint64(uint32(lo)),
					Accelerated: acc != 0,
					Online:      on != 0,
				})
			}
			return out
		},
		glRenderer: func() string { return cgl.GetString(cgl.RENDERER) },

		genRenderbuffer: func() uint32 {
			var n uint32
			cgl.GenRenderbuffers(1, &n)
			return n
		},
		deleteRenderbuffer: func(name uint32) { cgl.DeleteRenderbuffers(1, &name) },
		bindRenderbuffer:   func(name uint32) { cgl.BindRenderbuffer(cgl.RENDERBUFFER, name) },
		renderbufferStorage: func(format uint32, w, h int32) {
			cgl.RenderbufferStorage(cgl.RENDERBUFFER, format, w, h)
		},
		genFramebuffer: func() uint32 {
			var n uint32
			cgl.GenFramebuffers(1, &n)
			return n
		},
		deleteFramebuffer: func(name uint32) { cgl.DeleteFramebuffers(1, &name) },
		bindFramebuffer:   func(name uint32) { cgl.BindFramebuffer(cgl.FRAMEBUFFER, name) },
		framebufferTexture: func(texture uint32) {
			cgl.FramebufferTexture2D(cgl.FRAMEBUFFER, cgl.COLOR_ATTACHMENT0, cgl.TEXTURE_RECTANGLE, texture, 0)
		},
		framebufferRenderbuffer: func(rb uint32) {
			cgl.FramebufferRenderbuffer(cgl.FRAMEBUFFER, cgl.DEPTH_ATTACHMENT, cgl.RENDERBUFFER, rb)
		},
		checkFramebufferStatus: func() uint32 { return cgl.CheckFramebufferStatus(cgl.FRAMEBUFFER) },
		bindTexture:            func(name uint32) { cgl.BindTexture(cgl.TEXTURE_RECTANGLE, name) },
		texParameteri:          func(pname uint32, v int32) { cgl.TexParameteri(cgl.TEXTURE_RECTANGLE, pname, v) },
		viewport:               func(w, h int32) { cgl.Viewport(0, 0, w, h) },
		getError:               cgl.GetError,
		flush:                  cgl.Flush,
		fenceSync:              func() uintptr { return cgl.FenceSync(cgl.SYNC_GPU_COMMANDS_COMPLETE, 0) },
		clientWaitSync: func(sync uintptr, timeout uint64) uint32 {
			return cgl.ClientWaitSync(sync, cgl.SYNC_FLUSH_COMMANDS_BIT, timeout)
		},
		deleteSync: cgl.DeleteSync,

		createPixelBuffer: func(w, h int) (uintptr, int32) {
			attrs := cf.DictionaryCreate([]uintptr{cv.MetalCompatibilityKey()}, []uintptr{cf.BooleanTrue()})
			defer cf.Release(attrs)
			var pb uintptr
			code := cv.PixelBufferCreate(cf.AllocatorDefault(), uintptr(w), uintptr(h), cv.PixelFormatType32BGRA, attrs, &pb)
			return pb, code
		},
		retain:      cf.Retain,
		release:     cf.Release,
		retainCount: cf.GetRetainCount,
		createTextureCache: func(ctx, pix uintptr) (uintptr, int32) {
			var cache uintptr
			code := cv.OpenGLTextureCacheCreate(cf.AllocatorDefault(), 0, ctx, pix, 0, &cache)
			return cache, code
		},
		createTexture: func(cache, pb uintptr) (uintptr, int32) {
			var tex uintptr
			code := cv.OpenGLTextureCacheCreateTextureFromImage(cf.AllocatorDefault(), cache, pb, 0, &tex)
			return tex, code
		},
		flushTextureCache: func(cache uintptr) { cv.OpenGLTextureCacheFlush(cache, 0) },
		textureName:       cv.OpenGLTextureGetName,
		lockBase:          func(pb uintptr) int32 { return cv.PixelBufferLockBaseAddress(pb, 0) },
		unlockBase:        func(pb uintptr) int32 { return cv.PixelBufferUnlockBaseAddress(pb, 0) },
		baseAddress:       cv.PixelBufferGetBaseAddress,
		bytesPerRow:       func(pb uintptr) int { return int(cv.PixelBufferGetBytesPerRow(pb)) },

		renderCreate: func(h libmpv.Handle, params []libmpv.RenderParam) (libmpv.RenderContext, int32) {
			return h.RenderContextCreateRaw(params)
		},
		renderSetUpdate: func(r libmpv.RenderContext, cb, ctx uintptr) { r.SetUpdateCallbackRaw(cb, ctx) },
		renderUpdate:    func(r libmpv.RenderContext) uint64 { return r.Update() },
		renderRender:    func(r libmpv.RenderContext, params []libmpv.RenderParam) int32 { return r.RenderRaw(params) },
		renderFree:      func(r libmpv.RenderContext) { r.FreeRaw() },
	}
}
