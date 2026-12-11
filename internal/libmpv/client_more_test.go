package libmpv

import (
	"errors"
	"testing"
	"time"
)

func TestWeakClientShutdown(t *testing.T) {
	if err := Load(); errors.Is(err, ErrNotFound) {
		t.Skip(err)
	} else if err != nil {
		t.Fatal(err)
	}
	h, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	c, err := h.CreateWeakClient("videoout_test")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ObserveProperty(1, "pause", FormatNone); err != nil {
		t.Fatal(err)
	}
	got := make(chan EventID, 16)
	go func() {
		for {
			ev := c.WaitEvent(-1)
			got <- ev.ID
			if ev.ID == EventShutdown {
				c.Destroy()
				return
			}
		}
	}()
	if err := h.SetPropertyString("pause", "yes"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	// The weak client sees changes on the shared core.
	for sawChange := false; !sawChange; {
		select {
		case id := <-got:
			sawChange = id == EventPropertyChange
		case <-deadline:
			t.Fatal("no property change")
		}
	}
	// The host's mpv_destroy of its only strong handle must reach the weak
	// client as a shutdown.
	done := make(chan struct{})
	go func() { mpvDestroy(uintptr(h)); close(done) }()
	for {
		select {
		case id := <-got:
			if id == EventShutdown {
				select {
				case <-done:
				case <-deadline:
					t.Fatal("host mpv_destroy did not return")
				}
				return
			}
		case <-deadline:
			t.Fatal("no shutdown event")
		}
	}
}
