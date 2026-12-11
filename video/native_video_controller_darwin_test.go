package video

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

func TestControllerInitFailureKeepsDispatcherAndAllowsRetry(t *testing.T) {
	t.Run("Goexit", func(t *testing.T) { testControllerInitFailure(t, runtime.Goexit, "") })
	t.Run("Return", func(t *testing.T) { testControllerInitFailure(t, func() {}, "") })
	t.Run("Panic", func(t *testing.T) {
		testControllerInitFailure(t, func() { panic("host handler stopped") }, "host handler stopped")
	})
}

func testControllerInitFailure(t *testing.T, finishHandler func(), wantDetail string) {
	t.Helper()
	h := testutil.HWTestHandle(t)
	defer h.TerminateDestroy()
	occupied, err := h.NewSWRender()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if occupied != 0 {
			occupied.Free()
		}
	}()

	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, OnVideoOutputResize)
	cfg := NewVideoControllerConfiguration()
	cfg.EnableHardwareAcceleration = false
	exits := make(chan int, 1)
	SetExitHandler(func(code int) {
		main.Sync(func() { exits <- code })
		finishHandler()
	})
	defer SetExitHandler(nil)

	failed := make(chan error, 1)
	go func() {
		_, err := CreateNativeVideoController(h, cfg, m)
		failed <- err
	}()
	select {
	case err := <-failed:
		if err == nil || !strings.Contains(err.Error(), "render context") || !strings.Contains(err.Error(), wantDetail) {
			t.Fatalf("creation error = %v, want a render context error with detail %q", err, wantDetail)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("creation did not return its initialization error")
	}
	select {
	case code := <-exits:
		if code != 1 {
			t.Fatalf("handler code = %d, want 1", code)
		}
	default:
		t.Fatal("exit handler could not use the shared dispatcher")
	}
	reg.waitFor(t, 0, "Unregister(-1)", func(e voEvent) bool {
		return e.kind == "Unregister" && e.id == -1
	})
	if events := reg.snapshot(); len(events) != 1 {
		t.Fatalf("failed output sent unexpected texture registry events: %v", events)
	}

	occupied.Free()
	occupied = 0
	ctrl, err := CreateNativeVideoController(h, cfg, m)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if ctrl.ID() == 0 {
		t.Fatal("retry did not register a texture")
	}
	var vo *VideoOutput
	main.Sync(func() { vo = m.videoOutputs[int64(h)] })
	ctrl.Dispose()
	select {
	case <-vo.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("retried output did not close")
	}
}

func TestQueryDecoders(t *testing.T) {
	h := testutil.HWTestHandle(t)
	defer h.TerminateDestroy()
	decoders := queryDecoders(int64(h))
	for _, name := range []string{"h264", "aac"} {
		if _, ok := decoders[name]; !ok {
			t.Errorf("no %s in %d decoders", name, len(decoders))
		}
	}
}

func TestQueryDecodersKeepsEmptyResultStableOnRetry(t *testing.T) {
	h := testutil.HWTestHandle(t)
	defer h.TerminateDestroy()
	uninitialized, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	defer uninitialized.TerminateDestroy()

	saved := queryDecodersSet
	queryDecodersSet = map[string]struct{}{}
	t.Cleanup(func() { queryDecodersSet = saved })
	failed := queryDecoders(int64(uninitialized))
	if len(failed) != 0 {
		t.Fatalf("query before initialization returned %d decoders", len(failed))
	}
	retried := queryDecoders(int64(h))
	if _, found := retried["h264"]; !found {
		t.Fatal("retry with initialized handle did not find h264")
	}
	if len(failed) != 0 {
		t.Fatalf("retry mutated the earlier result to contain %d decoders", len(failed))
	}
}

// create → load rgb.mp4 → the id is set and rect becomes 64x48.
func TestNativeVideoControllerEndToEnd(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, OnVideoOutputResize)
	handle := int64(h)

	// Different from the handle's own options, to see the sets.
	if c := h.SetPropertyStringRaw("hwdec", "no"); c != 0 {
		t.Fatalf("set hwdec = %d", c)
	}
	if c := h.SetPropertyStringRaw("vid", "no"); c != 0 {
		t.Fatalf("set vid = %d", c)
	}

	ctrl, err := CreateNativeVideoController(h, NewVideoControllerConfiguration(), m)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"vo", "libmpv"}, {"hwdec", "auto"}, {"vid", "auto"}} {
		if got, err := h.GetPropertyString(kv[0]); err != nil || got != kv[1] {
			t.Errorf("%s = %q, %v; want %q", kv[0], got, err, kv[1])
		}
	}

	events := reg.snapshot()
	if len(events) == 0 || events[0].kind != "Register" {
		t.Fatalf("events = %v, want Register first", events)
	}
	id := events[0].id
	if got := ctrl.ID(); got != id {
		t.Fatalf("ID = %d, want the registered %d", got, id)
	}
	if again, err := CreateNativeVideoController(h, NewVideoControllerConfiguration(), m); err != nil || again != ctrl {
		t.Fatalf("second create = %p, %v; want the cached %p", again, err, ctrl)
	}

	playingTestHandle(t, h)
	select {
	case <-ctrl.WaitUntilFirstFrameRendered():
	case <-time.After(10 * time.Second):
		t.Fatal("first frame not rendered within 10s")
	}
	if w, ht := ctrl.Rect(); w != 64 || ht != 48 {
		t.Fatalf("Rect = %vx%v, want 64x48", w, ht)
	}
	if got := ctrl.ID(); got != id {
		t.Fatalf("ID = %d after the resize, want %d", got, id)
	}

	var vo *VideoOutput
	main.Sync(func() { vo = m.videoOutputs[handle] })
	ctrl.Dispose()
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("texture not closed within 10s of Dispose")
	}
	// The texture is closed, so terminating mpv does not abort.
	h.TerminateDestroy()
}
