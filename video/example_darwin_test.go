package video_test

import (
	"sync"

	"github.com/Gumplefik/mediakit-go/video"
)

// hostRegistry is a minimal TextureRegistry: it keeps the textures by id and
// hands frames to the host's renderer.
type hostRegistry struct {
	mu       sync.Mutex
	next     int64
	textures map[int64]video.Texture
	onFrame  func(id int64, t video.Texture)
}

func (r *hostRegistry) Register(t video.Texture) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	r.textures[r.next] = t
	return r.next
}

func (r *hostRegistry) Unregister(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.textures, id)
}

func (r *hostRegistry) TextureFrameAvailable(id int64) {
	r.mu.Lock()
	t := r.textures[id]
	r.mu.Unlock()
	if t != nil {
		r.onFrame(id, t)
	}
}

// Example shows the calls a host makes; it is compiled, not run.
func Example() {
	var hostHandle uintptr // the host's initialized mpv_handle
	libmpvPath := "/opt/homebrew/lib/libmpv.2.dylib"

	if err := video.LoadLibMPV(libmpvPath); err != nil {
		return
	}

	main := video.NewSerialQueue() // or the host's own Dispatcher
	defer main.Close()

	registry := &hostRegistry{
		textures: map[int64]video.Texture{},
		onFrame: func(id int64, t video.Texture) {
			pb := t.CopyPixelBuffer() // +1 CVPixelBufferRef, or 0
			if pb != 0 {
				// draw pb, then CFRelease(pb)
			}
		},
	}
	manager := video.NewVideoOutputManager(registry, main, video.OnVideoOutputResize)

	cfg := video.NewVideoControllerConfiguration()
	controller, err := video.CreateNativeVideoController(video.MPVHandle(hostHandle), cfg, manager)
	if err != nil {
		return
	}

	// From the host's mpv event loop, on video-params changes:
	controller.OnVideoParams(1920, 1080, 0)

	<-controller.WaitUntilFirstFrameRendered()
	_ = controller.ID() // texture id the registry returned
	w, h := 1280, 720
	controller.SetSize(&w, &h) // fixed output size; SetSize(nil, nil) follows the video

	controller.Dispose()
	// The texture closes in the background; mpv_terminate_destroy only after it has.
}
