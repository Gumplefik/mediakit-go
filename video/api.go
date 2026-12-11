package video

import (
	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/exitctl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/mpvhelpers"
	"github.com/Gumplefik/mediakit-go/video/internal/texture"
)

// The names below live in internal packages and are re-exported here, so
// that package video stays the one public entry point.

// Size stands in for CGSize.
type Size = geom.Size

// Dispatcher stands in for DispatchQueue.main.
type Dispatcher = dispatch.Dispatcher

// SerialQueue stands in for DispatchQueue.main: one OS-thread-locked
// goroutine running jobs in FIFO order. It is not an upstream port.
type SerialQueue = dispatch.SerialQueue

// NewSerialQueue starts the queue goroutine.
func NewSerialQueue() *SerialQueue { return dispatch.NewSerialQueue() }

// Worker ports Worker (Worker.swift:4-76): a single dedicated thread running
// enqueued jobs in FIFO order.
type Worker = dispatch.Worker

// NewWorker ports init() (Worker.swift:13-16): creates and starts the thread.
func NewWorker() *Worker { return dispatch.NewWorker() }

// SetExitHandler replaces what upstream's exit(code) does. A nil handler
// restores os.Exit.
//
// port: on initialization failure the handler runs on a separate goroutine. It may
// return or call runtime.Goexit to keep the process running. The initialization
// error is delivered after the handler finishes. A handler panic is reported
// with that error.
func SetExitHandler(f func(code int)) { exitctl.SetExitHandler(f) }

// MPVVideoOutParams is MPVVideoOutParams.swift:5-14: mpv's video-out-params
// display width, display height and rotation in degrees.
type MPVVideoOutParams = mpvhelpers.MPVVideoOutParams

// GetVideoOutParams is MPVHelpers.getVideoOutParams (MPVHelpers.swift:17-37).
// It reads mpv's video-out-params property; the zero value when it is not
// available.
func GetVideoOutParams(handle MPVHandle) MPVVideoOutParams {
	return mpvhelpers.GetVideoOutParams(handle)
}

// SwappableObjectManager ports SwappableObjectManager
// (SwappableObjectManager.swift): the triple-buffer rotation.
type SwappableObjectManager[T any] = texture.SwappableObjectManager[T]

// NewSwappableObjectManager ports init(objects:skipCheckArgs:).
func NewSwappableObjectManager[T any](objects []T, skipCheckArgs bool) *SwappableObjectManager[T] {
	return texture.NewSwappableObjectManager(objects, skipCheckArgs)
}
