// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/gl/TextureGLContext.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package texture

import (
	"runtime"

	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// TextureGLContext ports TextureGLContext (TextureGLContext.swift:5-45): one
// pixel buffer, its CVOpenGLTexture, and the framebuffer mpv renders into.
type TextureGLContext struct {
	// port: ARC; close runs when the last strong reference is released.
	refCount
	context      uintptr // CGLContextObj
	renderBuffer uint32
	frameBuffer  uint32
	texture      uintptr // CVOpenGLTexture
	pixelBuffer  uintptr // CVPixelBuffer
}

// newTextureGLContext ports init(context:textureCache:size:)
// (TextureGLContext.swift:12-37).
func newTextureGLContext(context, textureCache uintptr, size geom.Size) *TextureGLContext {
	c := &TextureGLContext{}
	// port: ARC; the caller holds the first strong reference.
	c.refCount.init(func() {
		// port: Swift threads cannot migrate; close makes several CGL/GL calls
		// that need the same OS thread, and the last release may come from any
		// goroutine (CopyPixelBuffer). Nests safely on the worker.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		c.close()
	})
	c.context = context

	c.pixelBuffer = createPixelBuffer(size)

	c.texture = createTexture(
		textureCache,
		c.pixelBuffer,
	)

	c.renderBuffer = createRenderBuffer(
		context,
		size,
	)

	c.frameBuffer = createFrameBuffer(
		context,
		c.renderBuffer,
		c.texture,
		size,
	)
	return c
}

// close ports deinit (TextureGLContext.swift:39-44), followed by the
// releases ARC does after it. It runs from release (port: ARC); tests may
// call it directly on a context nobody else references.
func (c *TextureGLContext) close() {
	deletePixeBuffer(c.context, c.pixelBuffer)
	deleteTexture(c.context, c.texture)
	deleteRenderBuffer(c.context, c.renderBuffer)
	deleteFrameBuffer(c.context, c.frameBuffer)

	// port: ARC releases the stored CF properties after deinit, in
	// declaration order: texture, then pixelBuffer (R§10.4).
	nat.CFRelease(c.texture, "tex")
	nat.CFRelease(c.pixelBuffer, "pb")
}
