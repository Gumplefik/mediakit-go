// Package videoout renders an mpv player's video into CVPixelBuffers on
// macOS, reliably: it is layer 2 of mediakit-go.
//
// Package video (layer 1) is a faithful port of media_kit, with media_kit's
// known problems kept. videoout does the same job without them:
//
//   - One Close: it returns once everything is released, after which the
//     host may call mpv_terminate_destroy, unless it passed ownership via
//     TerminateOnClose. With a host-owned handle, videoout also releases its
//     render context in time if the host destroys mpv first.
//   - Failures are returned as errors; nothing exits the process.
//   - It renders with OpenGL into IOSurface-backed pixel buffers (the HW
//     path) and falls back to mpv's software renderer (the SW path) if that
//     cannot be created or keeps failing. If both fail, Open returns
//     ErrNoRenderer, or the Output reports PathNone, so the host can use its
//     own fallback.
//   - Both paths output the picture upright, rotation applied.
//   - No main-thread dispatcher: rendering runs on a thread of its own that
//     never waits on the host and never calls libmpv's client API.
//
// macOS only; on other platforms Open returns ErrUnsupported.
package videoout

import (
	"errors"
	"log/slog"
)

// Path is the renderer an Output is using.
type Path int

const (
	// PathNone: no renderer; the Output has failed or is closed.
	PathNone Path = iota
	// PathHW: mpv's OpenGL renderer into IOSurface-backed pixel buffers.
	PathHW
	// PathSW: mpv's software renderer into pixel buffers.
	PathSW
)

func (p Path) String() string {
	switch p {
	case PathHW:
		return "hw"
	case PathSW:
		return "sw"
	}
	return "none"
}

// Mode chooses which paths Open may use.
type Mode int

const (
	// ModeAuto tries the HW path and falls back to the SW path.
	ModeAuto Mode = iota
	// ModeHWOnly uses the HW path only.
	ModeHWOnly
	// ModeSWOnly uses the SW path only.
	ModeSWOnly
)

// Options configures Open. The zero value is usable.
type Options struct {
	Mode Mode
	// Width and Height fix the output size in pixels, as displayed (after
	// rotation). Zero follows the video's display size; each is independent.
	// With both set, frames are drawn at that size even before mpv reports
	// the video's size.
	Width, Height int
	// Hwdec is mpv's hwdec. Empty picks videotoolbox for the HW path and
	// videotoolbox-copy for the SW path, switching on fallback.
	Hwdec string
	// GPURegistryID picks the GPU the HW path renders on, by its IORegistry
	// ID (Metal's MTLDevice.registryID). Zero lets the system choose. Use the
	// GPU that displays the frames, so they need no copy between GPUs.
	GPURegistryID uint64
	// Logger receives what videoout does: the libmpv loaded, the path and
	// GPU chosen, fallbacks and their causes, render errors, teardown. Nil
	// logs nothing. Records are delivered asynchronously, in order; a full
	// queue (64 records) drops new ones. Close does not wait for the
	// handler; records queued before it are still delivered. Only the
	// handler's Enabled runs on videoout's threads: keep it fast, and do not
	// call Close from it.
	Logger *slog.Logger
	// OnFrame is called when a new frame can be taken with CopyPixelBuffer.
	// It runs on a goroutine of its own, never concurrently with itself or
	// OnPathChange; calls that would queue up are merged into one.
	OnFrame func()
	// OnPathChange is called after a fallback (to PathSW, with its cause),
	// including at Open, or an active Output's failure (PathNone, with Err's
	// error). Same goroutine as OnFrame. A startup notification may run
	// before Open returns. After a runtime failure the file stays loaded
	// with vid=no (selecting video with no render context would make mpv
	// unload it); the host selects the track again once it has another
	// video output.
	OnPathChange func(p Path, cause error)
	// TerminateOnClose transfers responsibility for destroying the handle to
	// the Output after a successful Open. The host must not destroy it.
	// Close calls mpv_terminate_destroy even if mpv has received quit.
	TerminateOnClose bool
}

var (
	// ErrNoRenderer: no allowed path could be created. The error Open
	// returns wraps it and each path's cause.
	ErrNoRenderer = errors.New("videoout: no renderer available")
	// ErrClosed: the Output is closed.
	ErrClosed = errors.New("videoout: closed")
	// ErrShutdown: mpv was destroyed before Close.
	ErrShutdown = errors.New("videoout: mpv was shut down")
	// ErrNoVideo: the libmpv build has no video decoders (an audio-only
	// build).
	ErrNoVideo = errors.New("videoout: libmpv has no video decoders")
	// ErrUnsupported: the platform has no implementation yet.
	ErrUnsupported = errors.New("videoout: unsupported platform")
)
