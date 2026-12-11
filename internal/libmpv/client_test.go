package libmpv

import (
	"errors"
	"testing"
	"unsafe"
)

func TestHandleLifecycleAndSWRender(t *testing.T) {
	if err := Load(); errors.Is(err, ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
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

// M2: property events keep their format, exact int64 values, strings, and
// whether the property was available.
func TestDecodePropertyEvent(t *testing.T) {
	name := append([]byte("prop"), 0)
	decode := func(format Format, data unsafe.Pointer) Event {
		prop := cEventProperty{name: &name[0], format: int32(format), data: data}
		return decodeEvent(&cEvent{id: int32(EventPropertyChange), data: unsafe.Pointer(&prop)})
	}

	big := int64(9007199254740993) // 2^53 + 1, not representable as float64
	if ev := decode(FormatInt64, unsafe.Pointer(&big)); !ev.Available || ev.Format != FormatInt64 || ev.Int64 != big || ev.Name != "prop" {
		t.Errorf("int64 event = %+v", ev)
	}

	title := append([]byte("Big Buck Bunny"), 0)
	titlePtr := &title[0]
	if ev := decode(FormatString, unsafe.Pointer(&titlePtr)); !ev.Available || ev.String != "Big Buck Bunny" {
		t.Errorf("string event = %+v", ev)
	}

	zero := 0.0
	if ev := decode(FormatDouble, unsafe.Pointer(&zero)); !ev.Available || ev.Double != 0 {
		t.Errorf("zero double event = %+v", ev)
	}
	if ev := decode(FormatDouble, nil); ev.Available {
		t.Errorf("unavailable property reported as available: %+v", ev)
	}
}
