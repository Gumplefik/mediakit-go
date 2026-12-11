package cv

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

func TestRenderRedFrameOpaque(t *testing.T) {
	if err := libmpv.Load(); errors.Is(err, libmpv.ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	_, file, _, _ := runtime.Caller(0)
	video := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "rgb.mp4")

	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	defer h.TerminateDestroy()
	for _, kv := range [][2]string{
		{"vo", "libmpv"}, {"hwdec", "auto-copy"}, {"keep-open", "yes"}, {"idle", "yes"},
		{"pause", "yes"}, {"osc", "no"}, {"input-default-bindings", "no"},
		{"input-vo-keyboard", "no"}, {"terminal", "no"}, {"audio-display", "no"},
		{"sub-auto", "no"}, {"ao", "null"},
	} {
		if err := h.SetOptionString(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	r, err := h.NewSWRender()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	signal := make(chan struct{}, 1)
	r.SetUpdateFunc(func() {
		select {
		case signal <- struct{}{}:
		default:
		}
	})
	if err := h.Command("loadfile", video); err != nil {
		t.Fatal(err)
	}
	// The callback may fire for events other than a new frame; wait for one
	// whose Update carries UpdateFrame.
	deadline := time.After(3 * time.Second)
	fired := 0
	for ready := false; !ready; {
		select {
		case <-signal:
			fired++
			ready = r.Update()&libmpv.UpdateFrame != 0
		case <-deadline:
			t.Fatalf("no frame ready within 3s (update callback fired %d times)", fired)
		}
	}
	t.Logf("update callback fired %d times before the first frame", fired)

	pool, err := NewPool(64, 48)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Release()
	buf, err := pool.Get()
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Release()
	if w, h := buf.Size(); w != 64 || h != 48 {
		t.Fatalf("size = %dx%d", w, h)
	}
	ptr, stride, err := buf.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Unlock()
	if err := r.RenderSW(64, 48, stride, SWFormat, ptr); err != nil {
		t.Fatal(err)
	}
	Opaque(ptr, 64, 48, stride)
	px := unsafe.Slice((*byte)(ptr), stride*48)[24*stride+32*4:][:4]
	t.Logf("pixel BGRA = %v", px)
	if px[0] > 30 || px[1] > 30 || px[2] < 220 || px[3] != 255 {
		t.Fatalf("pixel BGRA = %v, want opaque red", px)
	}
}
