package video

import "github.com/Gumplefik/mediakit-go/video/internal/texture"

// ResizableTexture ports ResizableTextureProtocol.
type ResizableTexture = texture.ResizableTexture

// SafeResizableTexture ports SafeResizableTexture: it avoids data races
// between Resize and Render.
type SafeResizableTexture = texture.SafeResizableTexture

// NewSafeResizableTexture ports init(_:) (SafeResizableTexture.swift:20-22).
func NewSafeResizableTexture(child ResizableTexture) *SafeResizableTexture {
	return texture.NewSafeResizableTexture(child)
}

// TextureHW ports TextureHW: mpv's OpenGL renderer draws into IOSurface-backed
// pixel buffers.
type TextureHW = texture.TextureHW

// NewTextureHW ports init(handle:updateCallback:) (TextureHW.swift:18-36).
// Run it on an OS-thread-locked goroutine, as VideoOutput does on its worker.
//
// port: if initialization fails, the cause is logged and the exit handler
// is called. If it keeps the process alive, NewTextureHW returns nil.
// Use CreateNativeVideoController to receive the initialization error.
func NewTextureHW(handle int64, updateCallback func(), main Dispatcher) *TextureHW {
	return texture.NewTextureHW(handle, updateCallback, main)
}

// TextureGLContext ports TextureGLContext, one pixel buffer of TextureHW.
type TextureGLContext = texture.TextureGLContext

// TextureSW ports TextureSW: mpv's software renderer draws into a ring of
// three TextureSWContext pixel buffers.
type TextureSW = texture.TextureSW

// NewTextureSW ports init(handle:updateCallback:) (TextureSW.swift:26-38).
// The render context is created later, by initMPV on main. Before calling
// Render, wait for successful initialization (for example, with a dispatcher
// barrier called from outside its queue).
func NewTextureSW(handle int64, updateCallback func(), main Dispatcher) *TextureSW {
	return texture.NewTextureSW(handle, updateCallback, main)
}

// TextureSWContext ports TextureSWContext, one pixel buffer of TextureSW.
type TextureSWContext = texture.TextureSWContext
