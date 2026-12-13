//go:build !darwin && !windows

package video

import (
	"log"
	"runtime"
)

// VideoOutputManager is a stub on platforms that are not ported yet.
type VideoOutputManager struct {
	main Dispatcher
}

func NewVideoOutputManager(reg TextureRegistry, main Dispatcher, onResize ResizeFunc) *VideoOutputManager {
	return &VideoOutputManager{main: main}
}

func (m *VideoOutputManager) dispatcher() Dispatcher { return m.main }

func (m *VideoOutputManager) Create(handle int64, cfg VideoOutputConfiguration) {
	log.Printf("media_kit: VideoOutputManager is not ported on %s yet", runtime.GOOS)
}

func (m *VideoOutputManager) start(handle int64, cfg VideoOutputConfiguration) func() error {
	m.Create(handle, cfg)
	return nil
}

func (m *VideoOutputManager) SetSize(handle int64, width, height *int64) {
	log.Printf("media_kit: VideoOutputManager is not ported on %s yet", runtime.GOOS)
}

func (m *VideoOutputManager) Dispose(handle int64) {
	log.Printf("media_kit: VideoOutputManager is not ported on %s yet", runtime.GOOS)
}
