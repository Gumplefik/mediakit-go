// Package testutil holds test helpers shared by the video packages.
package testutil

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// TestdataPath returns the path of a file under the repository's testdata.
func TestdataPath(parts ...string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(append([]string{filepath.Dir(file), "..", "..", "testdata"}, parts...)...)
}

// HWTestHandle makes an initialized mpv handle for the HW render path. The
// caller destroys it.
func HWTestHandle(t *testing.T) libmpv.Handle {
	t.Helper()
	if err := libmpv.Load(); errors.Is(err, libmpv.ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"vo", "libmpv"}, {"vid", "auto"}, {"hwdec", "auto"},
		{"pause", "yes"}, {"keep-open", "yes"}, {"ao", "null"}, {"terminal", "no"},
	} {
		if c := h.SetOptionStringRaw(kv[0], kv[1]); c != 0 {
			h.TerminateDestroy()
			t.Fatalf("set option %s = %d", kv[0], c)
		}
	}
	if err := h.Initialize(); err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	return h
}

// OnWorker runs f on w and waits for it.
func OnWorker(w interface{ Enqueue(func()) }, f func()) {
	done := make(chan struct{})
	w.Enqueue(func() {
		defer close(done)
		f()
	})
	<-done
}
