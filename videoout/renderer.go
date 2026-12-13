//go:build darwin || windows

package videoout

import "errors"

// errBusy: every buffer is still published or held by a consumer, so the
// frame is skipped. It is not a render failure.
var errBusy = errors.New("videoout: all buffers in use")

// errUnsized: the renderer has no buffers yet, as the video's size is not
// known. mpv often publishes the size only after its video output has
// handed over the first frame, and it waits up to 0.2 s for each frame to
// be rendered: so the frame is skipped (renderer.skip) rather than left
// waiting.
var errUnsized = errors.New("videoout: no buffers yet")

// buffersPerSize is how many pixel buffers a renderer draws into in turn:
// one published, one a consumer may still hold, one to draw.
const buffersPerSize = 3

// renderer is one path's renderer. Every method runs on the render thread.
type renderer interface {
	path() Path
	// update checks whether mpv has a new frame to draw.
	update() (bool, error)
	// resize makes buffers of w x h, the displayed size; rot is the
	// clockwise rotation the SW path applies itself (the HW path's OpenGL
	// renderer rotates and gets 0).
	resize(w, h, rot int) error
	// render draws the current video frame into a free buffer and
	// publishes it. errBusy skips a frame and errUnsized asks for skip; any
	// other error is a failure.
	render() error
	// skip has mpv take the current frame without drawing it.
	skip() error
	// close releases everything; the renderer is not used afterwards.
	close()
}
