// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/gl/OpenGLHelpers.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

import (
	"fmt"
	"log"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/cv"
)

// The static methods of OpenGLHelpers (OpenGLHelpers.swift:5-264) are
// package functions.

// forceUnwrapPanic is what a Swift force-unwrap of nil does.
const forceUnwrapPanic = "Fatal error: Unexpectedly found nil while unwrapping an Optional value"

// pixelFormatAttributes is the attributes array of createPixelFormat
// (OpenGLHelpers.swift:7-19).
//
// port: the local array is a function so tests can compare it.
func pixelFormatAttributes() []int32 {
	// from mpv
	return []int32{
		cgl.PFAOpenGLProfile,
		cgl.OGLPVersion_3_2_Core,
		cgl.PFAAccelerated,
		cgl.PFADoubleBuffer,
		cgl.PFAColorSize, 64,
		cgl.PFAColorFloat,
		cgl.PFABackingStore,
		cgl.PFAAllowOfflineRenderers,
		cgl.PFASupportsAutomaticGraphicsSwitching,
		0,
	}
}

// createPixelFormat ports OpenGLHelpers.createPixelFormat
// (OpenGLHelpers.swift:6-26).
// port: return a missing format as an initialization error instead of trapping.
func createPixelFormat() (uintptr, error) {
	attributes := pixelFormatAttributes()

	var npix int32
	var pixelFormat uintptr
	// As upstream, a non-nil format is sufficient. The status diagnoses nil.
	status := nat.CGLChoosePixelFormat(attributes, &pixelFormat, &npix)

	if pixelFormat == 0 {
		err := fmt.Errorf("CGLChoosePixelFormat returned no format (%d)", status)
		log.Print(err)
		return 0, err
	}
	return pixelFormat, nil
}

// createContext ports OpenGLHelpers.createContext
// (OpenGLHelpers.swift:28-40).
// port: keep the CGL error log and let the constructor clean up before it
// invokes the exit handler. Report an unexpected nil context the same way.
func createContext(pixelFormat uintptr) (uintptr, error) {
	var context uintptr
	err := nat.CGLCreateContext(pixelFormat, 0, &context)
	if err != 0 /* kCGLNoError */ {
		message := nat.CGLErrorString(err)
		log.Print(message)
		return context, fmt.Errorf("CGLCreateContext: %s (%d)", message, err)
	}

	if context == 0 {
		err := fmt.Errorf("CGLCreateContext returned no context")
		log.Print(err)
		return 0, err
	}
	return context, nil
}

// createTextureCache ports OpenGLHelpers.createTextureCache
// (OpenGLHelpers.swift:42-59).
// port: return a missing cache as an error so the CGL context and pixel
// format can be released before invoking the exit handler.
func createTextureCache(context, pixelFormat uintptr) (uintptr, error) {
	var textureCache uintptr

	status := nat.CVOpenGLTextureCacheCreate(
		cf.AllocatorDefault(),
		0,
		context,
		pixelFormat,
		0,
		&textureCache,
	)
	// port: assert(cvret == kCVReturnSuccess, "CVOpenGLTextureCacheCreate")
	// is compiled out in release builds. As upstream, require a non-nil cache.

	if textureCache == 0 {
		err := fmt.Errorf("CVOpenGLTextureCacheCreate returned no cache (%d)", status)
		log.Print(err)
		return 0, err
	}
	return textureCache, nil
}

// createPixelBuffer ports OpenGLHelpers.createPixelBuffer
// (OpenGLHelpers.swift:61-80).
func createPixelBuffer(size Size) uintptr {
	var pixelBuffer uintptr

	// port: the Swift dictionary literal bridged `as CFDictionary`.
	attrs := nat.CFDictionaryCreate(
		[]uintptr{cv.MetalCompatibilityKey()},
		[]uintptr{cf.BooleanTrue()},
	)

	nat.CVPixelBufferCreate(
		cf.AllocatorDefault(),
		// port: Swift Int32(...)/Int(...) of a CGFloat traps on non-finite or out-of-range values; Go converts silently.
		uintptr(int(size.Width)),
		uintptr(int(size.Height)),
		cv.PixelFormatType32BGRA,
		attrs,
		&pixelBuffer,
	)
	// port: assert(cvret == kCVReturnSuccess, "CVPixelBufferCreate") is
	// compiled out in release builds; nothing is checked.

	// port: ARC releases the bridged dictionary after its last use.
	nat.CFRelease(attrs, "dict")

	// port: `return pixelBuffer!` crashes on nil.
	if pixelBuffer == 0 {
		panic(forceUnwrapPanic)
	}
	return pixelBuffer
}

// createTexture ports OpenGLHelpers.createTexture
// (OpenGLHelpers.swift:82-101).
func createTexture(textureCache, pixelBuffer uintptr) uintptr {
	var texture uintptr

	nat.CVOpenGLTextureCacheCreateTextureFromImage(
		cf.AllocatorDefault(),
		textureCache,
		pixelBuffer,
		0,
		&texture,
	)
	// port: assert(cvret == kCVReturnSuccess,
	// "CVOpenGLTextureCacheCreateTextureFromImage") is compiled out in release
	// builds; nothing is checked.

	// port: `return texture!` crashes on nil.
	if texture == 0 {
		panic(forceUnwrapPanic)
	}
	return texture
}

// createRenderBuffer ports OpenGLHelpers.createRenderBuffer
// (OpenGLHelpers.swift:103-128).
func createRenderBuffer(context uintptr, size Size) uint32 {
	nat.CGLSetCurrentContext(context)
	defer func() {
		glCheckError("createRenderBuffer")
		nat.CGLSetCurrentContext(0)
	}()

	var renderBuffer uint32
	nat.glGenRenderbuffers(1, &renderBuffer)
	nat.glBindRenderbuffer(cgl.RENDERBUFFER, renderBuffer)
	defer func() {
		nat.glBindRenderbuffer(cgl.RENDERBUFFER, 0)
	}()

	nat.glRenderbufferStorage(
		cgl.RENDERBUFFER,
		cgl.DEPTH24_STENCIL8,
		// port: Swift Int32(...)/Int(...) of a CGFloat traps on non-finite or out-of-range values; Go converts silently.
		int32(size.Width),
		int32(size.Height),
	)

	return renderBuffer
}

// createFrameBuffer ports OpenGLHelpers.createFrameBuffer
// (OpenGLHelpers.swift:130-184).
func createFrameBuffer(context uintptr, renderBuffer uint32, texture uintptr, size Size) uint32 {
	nat.CGLSetCurrentContext(context)
	defer func() {
		glCheckError("createFrameBuffer")
		nat.CGLSetCurrentContext(0)
	}()

	textureName := nat.CVOpenGLTextureGetName(texture)
	nat.glBindTexture(cgl.TEXTURE_RECTANGLE, textureName)
	defer func() {
		nat.glBindTexture(cgl.TEXTURE_RECTANGLE, 0)
	}()

	nat.glTexParameteri(
		cgl.TEXTURE_RECTANGLE,
		cgl.TEXTURE_MAG_FILTER,
		cgl.LINEAR,
	)
	nat.glTexParameteri(
		cgl.TEXTURE_RECTANGLE,
		cgl.TEXTURE_MIN_FILTER,
		cgl.LINEAR,
	)

	// port: Swift Int32(...)/Int(...) of a CGFloat traps on non-finite or out-of-range values; Go converts silently.
	nat.glViewport(0, 0, int32(size.Width), int32(size.Height))

	var frameBuffer uint32
	nat.glGenFramebuffers(1, &frameBuffer)
	nat.glBindFramebuffer(cgl.FRAMEBUFFER, frameBuffer)
	defer func() {
		nat.glBindFramebuffer(cgl.FRAMEBUFFER, 0)
	}()

	nat.glFramebufferTexture2D(
		cgl.FRAMEBUFFER,
		cgl.COLOR_ATTACHMENT0,
		cgl.TEXTURE_RECTANGLE,
		textureName,
		0,
	)

	nat.glFramebufferRenderbuffer(
		cgl.FRAMEBUFFER,
		cgl.DEPTH_ATTACHMENT,
		cgl.RENDERBUFFER,
		renderBuffer,
	)

	return frameBuffer
}

// deletePixelFormat ports OpenGLHelpers.deletePixelFormat
// (OpenGLHelpers.swift:186-188).
func deletePixelFormat(pixelFormat uintptr) {
	nat.CGLReleasePixelFormat(pixelFormat)
}

// deleteContext ports OpenGLHelpers.deleteContext
// (OpenGLHelpers.swift:190-193).
func deleteContext(context uintptr) {
	nat.CGLSetCurrentContext(0)
	nat.CGLReleaseContext(context)
}

// deleteTextureCache ports OpenGLHelpers.deleteTextureCache
// (OpenGLHelpers.swift:195-200).
func deleteTextureCache(textureCache uintptr) {
	nat.CVOpenGLTextureCacheFlush(textureCache, 0)

	// 'CVOpenGLTextureCacheRelease' is unavailable: Core Foundation objects are
	// automatically memory managed
}

// deletePixeBuffer ports OpenGLHelpers.deletePixeBuffer (upstream typo kept)
// (OpenGLHelpers.swift:202-208).
func deletePixeBuffer(context, pixelBuffer uintptr) {
	// 'CVPixelBufferRelease' is unavailable: Core Foundation objects are
	// automatically memory managed
}

// BUG: `glDeleteTextures` does not release `CVOpenGLTexture`.
// `CVOpenGLTextureCache` retains a direct or indirect reference to
// `IOSurface`, which causes a memory leak until `CVOpenGLTextureCache` is
// released.
//
// deleteTexture ports OpenGLHelpers.deleteTexture
// (OpenGLHelpers.swift:210-226).
func deleteTexture(context, texture uintptr) {
	nat.CGLSetCurrentContext(context)
	defer func() {
		glCheckError("deleteTexture")
		nat.CGLSetCurrentContext(0)
	}()

	textureName := nat.CVOpenGLTextureGetName(texture)
	nat.glDeleteTextures(1, &textureName)
}

// deleteRenderBuffer ports OpenGLHelpers.deleteRenderBuffer
// (OpenGLHelpers.swift:228-240).
func deleteRenderBuffer(context uintptr, renderBuffer uint32) {
	nat.CGLSetCurrentContext(context)
	defer func() {
		glCheckError("deleteRenderBuffer")
		nat.CGLSetCurrentContext(0)
	}()

	nat.glDeleteRenderbuffers(1, &renderBuffer)
}

// deleteFrameBuffer ports OpenGLHelpers.deleteFrameBuffer
// (OpenGLHelpers.swift:242-254).
func deleteFrameBuffer(context uintptr, frameBuffer uint32) {
	nat.CGLSetCurrentContext(context)
	defer func() {
		glCheckError("deleteFrameBuffer")
		nat.CGLSetCurrentContext(0)
	}()

	nat.glDeleteFramebuffers(1, &frameBuffer)
}

// glCheckError ports OpenGLHelpers.checkError (OpenGLHelpers.swift:256-263).
//
// port: renamed from checkError, which is MPVHelpers.checkError in this
// package.
func glCheckError(message string) {
	err := nat.glGetError()
	if err == 0 /* GL_NO_ERROR */ {
		return
	}

	log.Printf("OpenGLHelpers: error: %s: %d", message, err)
}
