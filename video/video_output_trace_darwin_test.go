//go:build mediakit_trace

package video

import (
	"strings"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// Per R§2.3, render runs on the worker: every mpv_render_context_render
// traced while a VideoOutput plays is on the worker.
func TestVideoOutputRenderOnWorker(t *testing.T) {
	for _, hw := range []bool{true, false} {
		t.Run(pathName(hw), func(t *testing.T) { testVideoOutputRenderOnWorker(t, hw) })
	}
}

func testVideoOutputRenderOnWorker(t *testing.T, hw bool) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, reg.onResize)
	handle := int64(h)

	var vo *VideoOutput
	trace.Start()
	main.Sync(func() {
		m.Create(handle, VideoOutputConfiguration{EnableHardwareAcceleration: hw})
		vo = m.videoOutputs[handle]
	})
	n := reg.waitFor(t, 0, "Resize(0x0)", func(e voEvent) bool { return e.kind == "Resize" })
	playingTestHandle(t, h)
	for range 3 {
		n = reg.waitFor(t, n, "TextureFrameAvailable", func(e voEvent) bool { return e.kind == "TextureFrameAvailable" })
	}
	main.Sync(func() { m.Dispose(handle) })
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		trace.Stop()
		// Terminating mpv with a live render context aborts the process,
		// so the handle is leaked.
		t.Fatal("texture not closed within 10s of Dispose; mpv handle leaked")
	}
	records := trace.Stop()

	renders := 0
	for _, r := range records {
		if strings.Contains(r, "mpv_render_context_render(") {
			renders++
			if !strings.HasPrefix(r, "worker: ") {
				t.Errorf("hw=%v: %s, want role worker", hw, r)
			}
		}
	}
	if renders < 3 {
		t.Errorf("hw=%v: %d renders traced, want at least 3", hw, renders)
	}
	// The texture is closed, so terminating mpv does not abort.
	h.TerminateDestroy()
}
