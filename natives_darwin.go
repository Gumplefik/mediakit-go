package mediakit

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// natives holds one method per native C function the darwin port calls,
// named exactly like the C function. Each records the call with trace, then
// calls the binding in internal/cgl, internal/cv or internal/cf.
type natives struct{}

var nat natives

var (
	loadNativesOnce sync.Once
	loadNativesErr  error
)

// loadNatives binds OpenGL.framework, CoreVideo and CoreFoundation.
//
// port: Swift links these frameworks at build time; there is no upstream
// equivalent of a failed load. It is an environment error, so it panics.
func loadNatives() {
	loadNativesOnce.Do(func() {
		if err := cgl.Load(); err != nil {
			loadNativesErr = err
			return
		}
		if err := cv.Load(); err != nil {
			loadNativesErr = err
			return
		}
		loadNativesErr = cf.Load()
	})
	if loadNativesErr != nil {
		panic(fmt.Sprintf("mediakit: cannot bind the darwin frameworks: %v", loadNativesErr))
	}
}

// hex formats an enum, as in the trace goldens.
func hex(v uint32) string { return fmt.Sprintf("0x%X", v) }

// CoreGraphics GL (CGL).

func (natives) CGLChoosePixelFormat(attribs []int32, pix *uintptr, npix *int32) int32 {
	trace("CGLChoosePixelFormat", fmt.Sprint(attribs))
	loadNatives()
	return cgl.ChoosePixelFormat(&attribs[0], pix, npix)
}

func (natives) CGLCreateContext(pix, share uintptr, ctx *uintptr) int32 {
	trace("CGLCreateContext", ref("pix", pix), ref("ctx", share))
	loadNatives()
	return cgl.CreateContext(pix, share, ctx)
}

func (natives) CGLErrorString(err int32) string {
	trace("CGLErrorString", err)
	loadNatives()
	return cgl.ErrorString(err)
}

func (natives) CGLSetCurrentContext(ctx uintptr) int32 {
	trace("CGLSetCurrentContext", ref("ctx", ctx))
	loadNatives()
	return cgl.SetCurrentContext(ctx)
}

func (natives) CGLReleasePixelFormat(pix uintptr) {
	trace("CGLReleasePixelFormat", ref("pix", pix))
	loadNatives()
	cgl.ReleasePixelFormat(pix)
}

func (natives) CGLReleaseContext(ctx uintptr) {
	trace("CGLReleaseContext", ref("ctx", ctx))
	loadNatives()
	cgl.ReleaseContext(ctx)
}

// OpenGL.

func (natives) glGenRenderbuffers(n int32, renderbuffers *uint32) {
	trace("glGenRenderbuffers", n)
	loadNatives()
	cgl.GenRenderbuffers(n, renderbuffers)
}

func (natives) glBindRenderbuffer(target, renderbuffer uint32) {
	trace("glBindRenderbuffer", hex(target), ref("rb", uintptr(renderbuffer)))
	loadNatives()
	cgl.BindRenderbuffer(target, renderbuffer)
}

func (natives) glRenderbufferStorage(target, internalformat uint32, width, height int32) {
	trace("glRenderbufferStorage", hex(target), hex(internalformat), width, height)
	loadNatives()
	cgl.RenderbufferStorage(target, internalformat, width, height)
}

func (natives) glDeleteRenderbuffers(n int32, renderbuffers *uint32) {
	trace("glDeleteRenderbuffers", n, ref("rb", uintptr(*renderbuffers)))
	loadNatives()
	cgl.DeleteRenderbuffers(n, renderbuffers)
}

func (natives) glBindTexture(target, texture uint32) {
	trace("glBindTexture", hex(target), ref("glname", uintptr(texture)))
	loadNatives()
	cgl.BindTexture(target, texture)
}

func (natives) glTexParameteri(target, pname uint32, param int32) {
	trace("glTexParameteri", hex(target), hex(pname), hex(uint32(param)))
	loadNatives()
	cgl.TexParameteri(target, pname, param)
}

func (natives) glDeleteTextures(n int32, textures *uint32) {
	trace("glDeleteTextures", n, ref("glname", uintptr(*textures)))
	loadNatives()
	cgl.DeleteTextures(n, textures)
}

func (natives) glViewport(x, y, width, height int32) {
	trace("glViewport", x, y, width, height)
	loadNatives()
	cgl.Viewport(x, y, width, height)
}

func (natives) glGenFramebuffers(n int32, framebuffers *uint32) {
	trace("glGenFramebuffers", n)
	loadNatives()
	cgl.GenFramebuffers(n, framebuffers)
}

func (natives) glBindFramebuffer(target, framebuffer uint32) {
	trace("glBindFramebuffer", hex(target), ref("fb", uintptr(framebuffer)))
	loadNatives()
	cgl.BindFramebuffer(target, framebuffer)
}

func (natives) glFramebufferTexture2D(target, attachment, textarget, texture uint32, level int32) {
	trace("glFramebufferTexture2D", hex(target), hex(attachment), hex(textarget), ref("glname", uintptr(texture)), level)
	loadNatives()
	cgl.FramebufferTexture2D(target, attachment, textarget, texture, level)
}

func (natives) glFramebufferRenderbuffer(target, attachment, renderbuffertarget, renderbuffer uint32) {
	trace("glFramebufferRenderbuffer", hex(target), hex(attachment), hex(renderbuffertarget), ref("rb", uintptr(renderbuffer)))
	loadNatives()
	cgl.FramebufferRenderbuffer(target, attachment, renderbuffertarget, renderbuffer)
}

func (natives) glDeleteFramebuffers(n int32, framebuffers *uint32) {
	trace("glDeleteFramebuffers", n, ref("fb", uintptr(*framebuffers)))
	loadNatives()
	cgl.DeleteFramebuffers(n, framebuffers)
}

func (natives) glFlush() {
	trace("glFlush")
	loadNatives()
	cgl.Flush()
}

func (natives) glGetError() uint32 {
	trace("glGetError")
	loadNatives()
	return cgl.GetError()
}

// CoreVideo.

func (natives) CVPixelBufferCreate(allocator, width, height uintptr, pixelFormatType uint32, pixelBufferAttributes uintptr, pixelBufferOut *uintptr) int32 {
	trace("CVPixelBufferCreate", ref("alloc", allocator), width, height, hex(pixelFormatType), ref("dict", pixelBufferAttributes))
	loadNatives()
	return cv.PixelBufferCreate(allocator, width, height, pixelFormatType, pixelBufferAttributes, pixelBufferOut)
}

func (natives) CVOpenGLTextureCacheCreate(allocator, cacheAttributes, cglContext, cglPixelFormat, textureAttributes uintptr, cacheOut *uintptr) int32 {
	trace("CVOpenGLTextureCacheCreate", ref("alloc", allocator), ref("dict", cacheAttributes), ref("ctx", cglContext), ref("pix", cglPixelFormat), ref("dict", textureAttributes))
	loadNatives()
	return cv.OpenGLTextureCacheCreate(allocator, cacheAttributes, cglContext, cglPixelFormat, textureAttributes, cacheOut)
}

func (natives) CVOpenGLTextureCacheCreateTextureFromImage(allocator, textureCache, sourceImage, attributes uintptr, textureOut *uintptr) int32 {
	trace("CVOpenGLTextureCacheCreateTextureFromImage", ref("alloc", allocator), ref("cache", textureCache), ref("pb", sourceImage), ref("dict", attributes))
	loadNatives()
	return cv.OpenGLTextureCacheCreateTextureFromImage(allocator, textureCache, sourceImage, attributes, textureOut)
}

func (natives) CVOpenGLTextureCacheFlush(textureCache uintptr, options uint64) {
	trace("CVOpenGLTextureCacheFlush", ref("cache", textureCache), options)
	loadNatives()
	cv.OpenGLTextureCacheFlush(textureCache, options)
}

func (natives) CVOpenGLTextureGetName(image uintptr) uint32 {
	trace("CVOpenGLTextureGetName", ref("tex", image))
	loadNatives()
	return cv.OpenGLTextureGetName(image)
}

func (natives) CVPixelBufferLockBaseAddress(pixelBuffer uintptr, lockFlags uint64) int32 {
	trace("CVPixelBufferLockBaseAddress", ref("pb", pixelBuffer), lockFlags)
	loadNatives()
	return cv.PixelBufferLockBaseAddress(pixelBuffer, lockFlags)
}

func (natives) CVPixelBufferUnlockBaseAddress(pixelBuffer uintptr, unlockFlags uint64) int32 {
	trace("CVPixelBufferUnlockBaseAddress", ref("pb", pixelBuffer), unlockFlags)
	loadNatives()
	return cv.PixelBufferUnlockBaseAddress(pixelBuffer, unlockFlags)
}

func (natives) CVPixelBufferGetBytesPerRow(pixelBuffer uintptr) uint {
	trace("CVPixelBufferGetBytesPerRow", ref("pb", pixelBuffer))
	loadNatives()
	return cv.PixelBufferGetBytesPerRow(pixelBuffer)
}

func (natives) CVPixelBufferGetBaseAddress(pixelBuffer uintptr) unsafe.Pointer {
	trace("CVPixelBufferGetBaseAddress", ref("pb", pixelBuffer))
	loadNatives()
	return cv.PixelBufferGetBaseAddress(pixelBuffer)
}

// CoreFoundation.

// CFDictionaryCreate takes the keys and values as slices; the allocator is
// kCFAllocatorDefault and the callbacks are the kCFTypeDictionary ones, as
// for a Swift dictionary bridged with `as CFDictionary`.
func (natives) CFDictionaryCreate(keys, values []uintptr) uintptr {
	trace("CFDictionaryCreate", len(keys))
	loadNatives()
	return cf.DictionaryCreate(keys, values)
}

// CFRelease also takes the trace kind of obj (pb, tex, cache, ...), so that
// the trace numbers it with the other references of that kind.
func (natives) CFRelease(obj uintptr, kind string) {
	trace("CFRelease", ref(kind, obj))
	loadNatives()
	cf.Release(obj)
}

// CFRetain takes the trace kind of obj, like CFRelease.
func (natives) CFRetain(obj uintptr, kind string) uintptr {
	trace("CFRetain", ref(kind, obj))
	loadNatives()
	return cf.Retain(obj)
}

// libmpv render API. libmpv is loaded by whoever created the mpv handle. The
// render params are traced as a list of type{fields}, ending with INVALID.

func (natives) mpv_render_context_create(res *libmpv.RenderContext, mpv libmpv.Handle, params []libmpv.RenderParam) int32 {
	trace("mpv_render_context_create", append([]any{ref("mpv", uintptr(mpv))}, renderParamsTrace(params)...)...)
	rc, code := mpv.RenderContextCreateRaw(params)
	*res = rc
	return code
}

func (natives) mpv_render_context_set_update_callback(ctx libmpv.RenderContext, callback, callbackCtx uintptr) {
	trace("mpv_render_context_set_update_callback", ref("rc", uintptr(ctx)), ref("fn", callback), ref("cbctx", callbackCtx))
	ctx.SetUpdateCallbackRaw(callback, callbackCtx)
}

func (natives) mpv_render_context_render(ctx libmpv.RenderContext, params []libmpv.RenderParam) int32 {
	trace("mpv_render_context_render", append([]any{ref("rc", uintptr(ctx))}, renderParamsTrace(params)...)...)
	return ctx.RenderRaw(params)
}

func (natives) mpv_render_context_free(ctx libmpv.RenderContext) {
	trace("mpv_render_context_free", ref("rc", uintptr(ctx)))
	ctx.FreeRaw()
}

// renderParamsTrace describes an mpv_render_param array for the trace, for
// example OPENGL_FBO{fb#1,64,48,0} or SW_STRIDE{256}.
func renderParamsTrace(params []libmpv.RenderParam) []any {
	out := make([]any, len(params))
	for i, p := range params {
		switch p.Type {
		case libmpv.RenderParamInvalid:
			out[i] = "INVALID"
		case libmpv.RenderParamAPIType:
			out[i] = group("API_TYPE", cString(p.Data))
		case libmpv.RenderParamOpenGLInitParams:
			ip := (*libmpv.OpenGLInitParams)(p.Data)
			out[i] = group("OPENGL_INIT_PARAMS", ref("fn", ip.GetProcAddress), ref("ptr", ip.GetProcAddressCtx))
		case libmpv.RenderParamOpenGLFBO:
			f := (*libmpv.OpenGLFBO)(p.Data)
			out[i] = group("OPENGL_FBO", ref("fb", uintptr(f.FBO)), f.W, f.H, f.InternalFormat)
		case libmpv.RenderParamSWSize:
			sz := (*[2]int32)(p.Data)
			out[i] = group("SW_SIZE", sz[0], sz[1])
		case libmpv.RenderParamSWFormat:
			out[i] = group("SW_FORMAT", cString(p.Data))
		case libmpv.RenderParamSWStride:
			out[i] = group("SW_STRIDE", *(*uintptr)(p.Data))
		case libmpv.RenderParamSWPointer:
			out[i] = group("SW_POINTER", ref("ptr", uintptr(p.Data)))
		default:
			out[i] = group(fmt.Sprint(p.Type), ref("ptr", uintptr(p.Data)))
		}
	}
	return out
}

// cString copies a NUL-terminated C string.
func cString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}
