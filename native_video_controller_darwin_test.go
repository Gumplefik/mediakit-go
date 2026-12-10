package mediakit

import (
	"testing"
	"time"
)

func TestQueryDecoders(t *testing.T) {
	h := hwTestHandle(t)
	defer h.TerminateDestroy()
	decoders := queryDecoders(int64(h))
	for _, name := range []string{"h264", "aac"} {
		if _, ok := decoders[name]; !ok {
			t.Errorf("no %s in %d decoders", name, len(decoders))
		}
	}
}

// create → load rgb.mp4 → the id is set and rect becomes 64x48.
func TestNativeVideoControllerEndToEnd(t *testing.T) {
	h := hwTestHandle(t)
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
