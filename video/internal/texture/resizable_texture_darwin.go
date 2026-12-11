// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/ResizableTextureProtocol.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package texture

import (
	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// ResizableTexture ports ResizableTextureProtocol
// (ResizableTextureProtocol.swift:9-12), which also inherits FlutterTexture
// (CopyPixelBuffer).
type ResizableTexture interface {
	Resize(size geom.Size)
	Render(size geom.Size)
	// CopyPixelBuffer returns a +1 retained CVPixelBufferRef or 0.
	CopyPixelBuffer() uintptr
}
