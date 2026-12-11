// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/VideoOutput.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

import (
	"log"
	"runtime"

	"github.com/Gumplefik/mediakit-go/internal/exitctl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/video/internal/texture"
)

// TextureUpdateCallback ports VideoOutput.TextureUpdateCallback
// (VideoOutput.swift:17-18). Will be called on the main thread.
type TextureUpdateCallback func(textureId int64, size Size)

// videoOutputIsSimulator ports VideoOutput.isSimulator
// (VideoOutput.swift:20-28): targetEnvironment(simulator) is never true for
// a macOS build.
const videoOutputIsSimulator = false

// VideoOutput ports VideoOutput (VideoOutput.swift:10-202). It creates and
// manipulates the different types of texture, handles resizing, rendering
// calls, and notifies the host when a new frame is available to render.
//
// To improve the user experience, a worker is used to execute heavy tasks on
// a dedicated thread.
type VideoOutput struct {
	handle                     libmpv.Handle
	enableHardwareAcceleration bool
	registry                   TextureRegistry
	textureUpdateCallback      TextureUpdateCallback
	worker                     *Worker
	width                      *int64
	height                     *int64
	texture                    *SafeResizableTexture
	textureId                  int64
	currentSize                Size
	disposed                   bool

	// port: ARC. The VideoOutputManager holds one reference, and so does
	// every job on the worker (they capture self strongly) and every update
	// callback while it runs ([weak self] loaded into that). dispose, the
	// deinit, runs when the last one is released, on that thread: never
	// while a job is queued or running.
	refCount

	// port: DispatchQueue.main, which Swift reaches as a global.
	main Dispatcher
	// port: ARC; the deinit of the TextureHW or TextureSW inside texture,
	// which SafeResizableTexture does not expose. Nil if initialization failed.
	closeTexture func()
	// port: the controller needs to observe initialization failures separately
	// from the upstream resize notification.
	initialization exitctl.Initialization
	// closed is closed once dispose has closed the texture. It has no
	// upstream counterpart (ARC frees the texture whenever the last
	// reference goes).
	closed chan struct{}
}

// NewVideoOutput ports init(handle:configuration:registry:textureUpdateCallback:)
// (VideoOutput.swift:42-63). onResize stands in for the textureUpdateCallback
// closure MediaKitVideoPlugin builds (MediaKitVideoPlugin.swift:84-98).
// The caller owns the returned reference and drops it with Release.
func NewVideoOutput(handle int64, cfg VideoOutputConfiguration, registry TextureRegistry, main Dispatcher, onResize ResizeFunc) *VideoOutput {
	return newVideoOutput(handle, cfg, registry, main, onResize, nil)
}

func newVideoOutput(handle int64, cfg VideoOutputConfiguration, registry TextureRegistry, main Dispatcher, onResize ResizeFunc, onFailure func(*VideoOutput)) *VideoOutput {
	vo := &VideoOutput{
		// VideoOutput.swift:34-39, the property initializers.
		worker:         NewWorker(),
		textureId:      -1,
		currentSize:    Size{Width: 0, Height: 0},
		main:           main,
		closed:         make(chan struct{}),
		initialization: exitctl.NewInitialization(),
	}
	// port: ARC; the reference returned to the caller.
	vo.refCount.init(vo.dispose)

	// port: OpaquePointer(bitPattern:) is nil for 0; assert(handle != nil,
	// "handle casting") is compiled out in release builds, and handle! then
	// crashes.
	if handle == 0 {
		panic(exitctl.ForceUnwrapPanic)
	}

	vo.handle = libmpv.Handle(handle)
	vo.width = geom.CopyDimension(cfg.Width)
	vo.height = geom.CopyDimension(cfg.Height)
	vo.enableHardwareAcceleration = cfg.EnableHardwareAcceleration
	vo.registry = registry
	// MediaKitVideoPlugin.swift:84-98: channel.invokeMethod("VideoOutput.Resize",
	// arguments: ["handle", "id", "rect": [top 0, left 0, width, height]]).
	vo.textureUpdateCallback = func(textureId int64, size Size) {
		onResize(handle, textureId, size.Width, size.Height)
	}

	// super.init()

	// port: ARC; the job holds self strongly until it has run.
	vo.retain()
	vo.worker.Enqueue(func() {
		defer vo.release()
		err := vo._init()
		if err != nil && onFailure != nil {
			onFailure(vo)
		}
		vo.initialization.Finish(err)
	})
	return vo
}

// waitUntilInitialized returns after texture initialization and registration,
// or returns the initialization error. Call from outside the dispatcher.
func (vo *VideoOutput) waitUntilInitialized() error {
	return vo.initialization.Wait()
}

// Release drops the reference NewVideoOutput returned.
//
// port: ARC. Swift frees the VideoOutput when its owner's last strong
// reference goes; here the caller says so. The deinit (dispose) runs then, or
// at the end of the last job still holding the VideoOutput, and the texture
// closes asynchronously after it. Call Release exactly once; the VideoOutput
// must not be used afterwards.
func (vo *VideoOutput) Release() {
	vo.release()
}

// dispose ports deinit (VideoOutput.swift:65-70). It runs when the last
// reference is released (see arc): on main, where VideoOutputManager or an
// update callback drops it, or on the worker, at the end of the last job.
func (vo *VideoOutput) dispose() {
	vo.worker.Cancel()

	vo.disposed = true
	vo.disposeTextureId()

	// port: ARC. Upstream, the TextureHW/TextureSW deinit runs when the last
	// reference to the SafeResizableTexture goes, which is Flutter's after
	// unregisterTexture has run on main. Here a goroutine waits for the
	// worker thread to stop (Wait), then main.Sync orders it after the
	// Unregister queued above, then closes the texture. It does not block the
	// thread running dispose, which may be the worker itself. The texture
	// must be closed before mpv_terminate_destroy (mpv aborts otherwise); see
	// closed.
	go func() {
		// port: CGL's current context is per thread; Close runs on one.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(vo.closed)

		vo.worker.Wait()
		vo.main.Sync(func() {})
		// port: ARC; releasing a texture that was never assigned is a no-op.
		if vo.closeTexture != nil {
			vo.closeTexture()
		}
	}()
}

// SetSize ports setSize(width:height:) (VideoOutput.swift:72-77). The new
// size applies from the next job on the worker. A nil width or height means
// the size mpv reports for the video.
func (vo *VideoOutput) SetSize(width, height *int64) {
	width, height = geom.CopyDimension(width), geom.CopyDimension(height)
	// port: ARC; the job holds self strongly until it has run.
	vo.retain()
	vo.worker.Enqueue(func() {
		defer vo.release()
		vo.width = width
		vo.height = height
	})
}

// _init ports _init() (VideoOutput.swift:79-127). It runs on the worker.
// port: return initialization failures to the controller.
func (vo *VideoOutput) _init() error {
	enableHardwareAcceleration := vo.enableHardwareAcceleration
	if videoOutputIsSimulator {
		enableHardwareAcceleration = false
	}

	log.Printf(
		"VideoOutput: enableHardwareAcceleration: %v", enableHardwareAcceleration,
	)

	if videoOutputIsSimulator {
		log.Printf(
			"VideoOutput: warning: hardware rendering is disabled in the iOS simulator, due to an incompatibility with OpenGL ES",
		)
	}

	var sw *TextureSW
	if enableHardwareAcceleration {
		t, err := texture.CreateTextureHW(
			int64(vo.handle),
			// Use `weak self` to prevent memory leaks
			vo.weakUpdateCallback,
			vo.main,
		)
		if err != nil {
			return exitctl.WaitForExitHandler(err)
		}
		vo.texture = NewSafeResizableTexture(t)
		vo.closeTexture = t.Close
	} else {
		sw = NewTextureSW(
			int64(vo.handle),
			// Use `weak self` to prevent memory leaks
			vo.weakUpdateCallback,
			vo.main,
		)
		vo.texture = NewSafeResizableTexture(sw)
		vo.closeTexture = sw.Close
	}

	// port: [weak self] is never nil here: the running job holds self
	// strongly. Submit registration behind SW initialization, as upstream.
	vo.main.Sync(func() {
		if sw != nil {
			// port: register only on success. On failure, the exit handler
			// may still be running, and the dispatcher must not wait on it.
			if done, err := texture.SWInitializationResult(sw); !done || err != nil {
				return
			}
		}
		vo.registerTextureId()
	})
	if sw != nil {
		// port: only failure can still be waiting on the handler here.
		return texture.WaitSWInitialization(sw)
	}
	return nil
}

// weakUpdateCallback ports the updateCallback closures passed to the
// textures (VideoOutput.swift:98-103, 111-116). It runs on main.
//
// port: [weak self]; tryRetain is the weak load, which fails once the deinit
// has run. The Go closure keeps vo's memory reachable, not alive.
func (vo *VideoOutput) weakUpdateCallback() {
	if !vo.tryRetain() {
		return
	}
	that := vo
	defer that.release()
	that.updateCallback()
}

// registerTextureId ports registerTextureId() (VideoOutput.swift:129-135).
// Must be run on the main thread.
func (vo *VideoOutput) registerTextureId() {
	// Textures must be registered on the platform thread.
	vo.textureId = vo.registry.Register(vo.texture)
	// textureUpdateCallback must run on the main thread
	vo.textureUpdateCallback(vo.textureId, Size{Width: 0, Height: 0})
}

// disposeTextureId ports disposeTextureId() (VideoOutput.swift:137-145).
func (vo *VideoOutput) disposeTextureId() {
	registry_ := vo.registry
	textureId_ := vo.textureId
	vo.textureId = -1
	vo.main.Async(func() {
		// Textures must be unregistered on the platform thread
		registry_.Unregister(textureId_)
	})
}

// updateCallback ports updateCallback() (VideoOutput.swift:147-151).
func (vo *VideoOutput) updateCallback() {
	// port: ARC; the job holds self strongly until it has run.
	vo.retain()
	vo.worker.Enqueue(func() {
		defer vo.release()
		vo._updateCallback()
	})
}

// _updateCallback ports _updateCallback() (VideoOutput.swift:153-181). It
// runs on the worker.
//
// port: the main.sync closures capture [weak self]; it is never nil there,
// as the running job holds self strongly, so they always run.
func (vo *VideoOutput) _updateCallback() {
	size := vo.videoSize()

	if size.Width == 0 || size.Height == 0 {
		return
	}

	if vo.currentSize != size {
		vo.currentSize = size

		vo.texture.Resize(size)
		vo.main.Sync(func() {
			// textureUpdateCallback must run on the main thread
			vo.textureUpdateCallback(vo.textureId, size)
		})
	}

	if vo.disposed {
		return
	}

	vo.texture.Render(size)
	vo.main.Sync(func() {
		// Textures must be marked as available from the main thread
		vo.registry.TextureFrameAvailable(vo.textureId)
	})
}

// videoSize ports the videoSize property (VideoOutput.swift:183-201); see
// the free function videoSize. It runs on the worker.
func (vo *VideoOutput) videoSize() Size {
	return videoSize(vo.width, vo.height, func() MPVVideoOutParams {
		return GetVideoOutParams(vo.handle)
	})
}
