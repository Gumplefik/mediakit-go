//go:build mediakit_trace

package texture

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// roleTrace keeps the records of role, without the update callbacks.
func roleTrace(records []string, role string) []string {
	var out []string
	for _, r := range records {
		if strings.HasPrefix(r, role+": ") && !strings.Contains(r, "mpv_update_callback") {
			out = append(out, r)
		}
	}
	return out
}

// The traces of initMPV (on main), render (SW params in the order SIZE,
// FORMAT, STRIDE, POINTER; unlock after pushAsReady), copyPixelBuffer and
// deinit follow R§2.2.
func TestTextureSWTrace(t *testing.T) {
	h := testutil.HWTestHandle(t)
	video := testutil.TestdataPath("rgb.mp4")
	main := dispatch.NewSerialQueue()
	defer main.Close()
	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	var tex *TextureSW
	trace.Start()
	testutil.OnWorker(w, func() { tex = NewTextureSW(int64(h), func() {}, main) })
	main.Sync(func() {})
	got := trace.Stop()
	want := []string{
		"main: mpv_render_context_create(mpv#1, API_TYPE{sw}, INVALID)",
		"main: mpv_render_context_set_update_callback(rc#1, fn#1, cbctx#1)",
	}
	if g := roleTrace(got, "main"); !reflect.DeepEqual(g, want) {
		t.Errorf("initMPV trace:\n got %q\nwant %q", got, want)
	}
	if g := roleTrace(got, "worker"); len(g) != 0 {
		t.Errorf("worker trace during construction = %q, want none", g)
	}

	size := geom.Size{Width: 64, Height: 48}
	testutil.OnWorker(w, func() { tex.Resize(size) })
	if err := h.Command("loadfile", video); err != nil {
		t.Fatal(err)
	}
	// Let mpv decode a frame, so that render draws video.
	time.Sleep(300 * time.Millisecond)

	if len(tex.textureContexts.available) == 0 {
		t.Fatal("no available context")
	}
	next := tex.textureContexts.available[0] // the one render takes
	stride := cv.PixelBufferGetBytesPerRow(next.pixelBuffer)
	t.Logf("CVPixelBufferGetBytesPerRow = %d", stride)

	trace.Start()
	testutil.OnWorker(w, func() { tex.Render(size) })
	pb := tex.CopyPixelBuffer()
	got = trace.Stop()
	cf.Release(pb)
	want = []string{
		"worker: CVPixelBufferLockBaseAddress(pb#1, 0)",
		"worker: CVPixelBufferGetBytesPerRow(pb#1)",
		"worker: CVPixelBufferGetBaseAddress(pb#1)",
		fmt.Sprintf("worker: mpv_render_context_render(rc#1, SW_SIZE{64,48}, SW_FORMAT{bgr0}, SW_STRIDE{%d}, SW_POINTER{ptr#1}, INVALID)", stride),
		"worker: CVPixelBufferUnlockBaseAddress(pb#1, 0)",
		"other: CFRetain(pb#1)",
	}
	if g := append(roleTrace(got, "worker"), lastCFRetain(got)); !reflect.DeepEqual(g, want) {
		t.Errorf("render trace:\n got %q\nwant %q", got, want)
	}

	trace.Start()
	testutil.OnWorker(w, func() { tex.Close() })
	got = roleTrace(trace.Stop(), "worker")
	want = []string{
		"worker: CFRelease(pb#1)",
		"worker: CFRelease(pb#2)",
		"worker: CFRelease(pb#3)",
		"worker: mpv_render_context_set_update_callback(rc#1, fn#nil, cbctx#nil)",
		"worker: mpv_render_context_free(rc#1)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("close trace:\n got %q\nwant %q", got, want)
	}
	if _, ok := textureCallbacks.Load(tex.callbackID); ok {
		t.Error("callback id still registered after Close")
	}
	h.TerminateDestroy()
}
