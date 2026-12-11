// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/SafeResizableTexture.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package texture

import (
	"sync"

	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// SafeResizableTexture ports SafeResizableTexture
// (SafeResizableTexture.swift:12-48): it avoids data races between Resize and
// Render.
//
// port: NSRecursiveLock becomes sync.Mutex. The class never calls itself while
// holding the lock, and the child does not call back into it.
type SafeResizableTexture struct {
	mu    sync.Mutex
	child ResizableTexture
}

// NewSafeResizableTexture ports init(_:) (SafeResizableTexture.swift:20-22).
func NewSafeResizableTexture(child ResizableTexture) *SafeResizableTexture {
	return &SafeResizableTexture{child: child}
}

// Resize ports resize(_:) (SafeResizableTexture.swift:24-28).
func (s *SafeResizableTexture) Resize(size geom.Size) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.child.Resize(size)
}

// Render ports render(_:) (SafeResizableTexture.swift:30-34).
func (s *SafeResizableTexture) Render(size geom.Size) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.child.Render(size)
}

// CopyPixelBuffer ports copyPixelBuffer() (SafeResizableTexture.swift:36-38);
// it is not locked upstream either.
func (s *SafeResizableTexture) CopyPixelBuffer() uintptr {
	return s.child.CopyPixelBuffer()
}
