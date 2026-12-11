// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/TextureSWContext.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package texture

import (
	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/exitctl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// TextureSWContext ports TextureSWContext (TextureSWContext.swift:5-40): one
// pixel buffer mpv's software renderer draws into.
type TextureSWContext struct {
	// port: ARC; close runs when the last strong reference is released.
	refCount
	pixelBuffer uintptr // CVPixelBuffer
}

// newTextureSWContext ports init(size:) (TextureSWContext.swift:8-10).
func newTextureSWContext(size geom.Size) *TextureSWContext {
	c := &TextureSWContext{}
	// port: ARC; the caller holds the first strong reference. close makes no
	// GL calls, so unlike TextureGLContext it does not lock the OS thread.
	c.refCount.init(c.close)
	c.pixelBuffer = textureSWContextCreatePixelBuffer(size)
	return c
}

// close ports deinit (TextureSWContext.swift:12-14), followed by the release
// ARC does after it. It runs from release (port: ARC).
func (c *TextureSWContext) close() {
	textureSWContextDisposePixelBuffer(c.pixelBuffer)

	// port: ARC releases the stored pixelBuffer after deinit.
	nat.CFRelease(c.pixelBuffer, "pb")
}

// textureSWContextCreatePixelBuffer ports TextureSWContext.createPixelBuffer
// (TextureSWContext.swift:16-34).
func textureSWContextCreatePixelBuffer(size geom.Size) uintptr {
	// port: the Swift dictionary literal bridged `as CFDictionary`.
	attrs := nat.CFDictionaryCreate(
		[]uintptr{cv.MetalCompatibilityKey()},
		[]uintptr{cf.BooleanTrue()},
	)

	var pixelBuffer uintptr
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
		panic(exitctl.ForceUnwrapPanic)
	}
	return pixelBuffer
}

// textureSWContextDisposePixelBuffer ports TextureSWContext.disposePixelBuffer
// (TextureSWContext.swift:36-39), which does nothing.
func textureSWContextDisposePixelBuffer(pixelBuffer uintptr) {
	// 'CVPixelBufferRelease' is unavailable: Core Foundation objects are
	// automatically memory managed
}
