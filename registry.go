package mediakit

// TextureRegistry stands in for FlutterTextureRegistry and the method channel.
type TextureRegistry interface {
	Register(t Texture) int64       // registry.register(texture)
	Unregister(id int64)            // registry.unregisterTexture(id)
	TextureFrameAvailable(id int64) // registry.textureFrameAvailable(id)
}

// Texture stands in for FlutterTexture.
type Texture interface {
	// CopyPixelBuffer returns, on darwin, a +1 retained CVPixelBufferRef or 0;
	// the caller CFReleases it.
	CopyPixelBuffer() uintptr
}

// ResizeFunc is the "VideoOutput.Resize" message: handle, texture id, rect
// width and height.
type ResizeFunc func(handle, id int64, width, height float64)
