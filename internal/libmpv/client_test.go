package libmpv

import (
	"testing"
	"unsafe"
)

func TestHandleLifecycleAndSWRender(t *testing.T) {
	if err := Load(); err != nil {
		t.Skipf("libmpv not installed: %v", err)
	}
	h, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	defer h.TerminateDestroy()
	for _, kv := range [][2]string{{"vo", "libmpv"}, {"ao", "null"}, {"terminal", "no"}} {
		if err := h.SetOptionString(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	if v, err := h.GetPropertyString("mpv-version"); err != nil || v == "" {
		t.Fatalf("mpv-version = %q, %v", v, err)
	}
	if _, err := h.GetDouble("no-such-property"); err == nil {
		t.Fatal("GetDouble of unknown property succeeded")
	}
	if err := h.SetPropertyString("pause", "yes"); err != nil {
		t.Fatal(err)
	}
	if paused, err := h.GetFlag("pause"); err != nil || !paused {
		t.Fatalf("pause = %v, %v", paused, err)
	}
	if err := h.ObserveProperty(7, "pause", FormatFlag); err != nil {
		t.Fatal(err)
	}
	var got Event
	for i := 0; i < 10; i++ {
		got = h.WaitEvent(1)
		if got.ID == EventPropertyChange {
			break
		}
	}
	if got.ID != EventPropertyChange || got.Name != "pause" || !got.Flag || got.ReplyUserdata != 7 {
		t.Fatalf("event = %+v", got)
	}

	r, err := h.NewSWRender()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	r.SetUpdateFunc(func() {})
	buf := make([]byte, 16*16*4)
	// With nothing loaded mpv may report an error or draw black; it must not crash.
	_ = r.RenderSW(16, 16, 16*4, "rgb0", unsafe.Pointer(&buf[0]))
	r.SetUpdateFunc(nil)
}
