package videoout

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// testLogger logs to stderr with -v (VIDEOOUT_LOG=1), else nowhere.
func testLogger() *slog.Logger {
	if os.Getenv("VIDEOOUT_LOG") != "" {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// loadForTest loads libmpv and the frameworks, skipping the test if libmpv
// is not installed.
func loadForTest(t *testing.T) {
	t.Helper()
	var paths []string
	if p := os.Getenv("VIDEOOUT_LIBMPV"); p != "" {
		paths = []string{p} // another build, such as media_kit's
	}
	if err := libmpv.Load(paths...); errors.Is(err, libmpv.ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	if err := loadNatives(); err != nil {
		t.Fatal(err)
	}
}

// newHandle makes an initialized mpv handle as a host would: video off
// until videoout enables it, no audio output, vo=libmpv.
func newHandle(t *testing.T) libmpv.Handle {
	t.Helper()
	loadForTest(t)
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"vid", "no"}, {"ao", "null"}, {"vo", "libmpv"}, {"keep-open", "yes"},
		{"idle", "yes"}, {"terminal", "no"}, {"volume", "0"},
	} {
		if err := h.SetOptionString(kv[0], kv[1]); err != nil {
			h.TerminateDestroy()
			t.Fatal(err)
		}
	}
	if err := h.Initialize(); err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	return h
}

// thread is an OS-thread-locked goroutine, the render thread of renderer
// tests.
type thread struct{ jobs chan func() }

func newThread(t *testing.T) *thread {
	th := &thread{jobs: make(chan func())}
	go func() {
		runtime.LockOSThread()
		for f := range th.jobs {
			f()
		}
	}()
	t.Cleanup(func() { close(th.jobs) })
	return th
}

// do runs f on the thread and waits for it.
func (th *thread) do(f func()) {
	done := make(chan struct{})
	th.jobs <- func() { defer close(done); f() }
	<-done
}

// load loads a file from testdata and waits until mpv reports its video
// size; it runs on the test goroutine, as a host's event loop would.
func load(t *testing.T, h libmpv.Handle, pause bool, parts ...string) (dw, dh, rot int64) {
	t.Helper()
	p := "no"
	if pause {
		p = "yes"
	}
	if err := h.SetPropertyString("pause", p); err != nil {
		t.Fatal(err)
	}
	if err := h.Command("loadfile", testutil.TestdataPath(parts...)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		dw, _ = h.GetInt64("video-out-params/dw")
		dh, _ = h.GetInt64("video-out-params/dh")
		rot, _ = h.GetInt64("video-out-params/rotate")
		if dw > 0 && dh > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no video-out-params for %v", parts)
	return
}

// Colours of testdata/mediakit/quadrants.mkv.
type rgb struct{ r, g, b uint8 }

var (
	red   = rgb{255, 0, 0}
	green = rgb{0, 255, 0}
	blue  = rgb{0, 0, 255}
	white = rgb{255, 255, 255}
	black = rgb{0, 0, 0}
)

// pixel reads pb's pixel at (x, y), and its size.
func pixel(t *testing.T, pb uintptr, x, y int) (c rgb, w, h int) {
	t.Helper()
	const readOnly = 1
	if code := cv.PixelBufferLockBaseAddress(pb, readOnly); code != 0 {
		t.Fatalf("lock: %d", code)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	w, h = int(cv.PixelBufferGetWidth(pb)), int(cv.PixelBufferGetHeight(pb))
	stride := int(cv.PixelBufferGetBytesPerRow(pb))
	p := unsafe.Slice((*byte)(unsafe.Add(cv.PixelBufferGetBaseAddress(pb), y*stride+x*4)), 4)
	return rgb{p[2], p[1], p[0]}, w, h
}

func near(a, b rgb) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) < 40 && int(y)-int(x) < 40 }
	return d(a.r, b.r) && d(a.g, b.g) && d(a.b, b.b)
}

func TestColorComparisonRejectsOppositeChannels(t *testing.T) {
	if near(black, white) || near(white, black) || near(red, blue) {
		t.Fatal("opposite colors compared equal")
	}
}

// checkQuadrants checks the centre of each quadrant of pb: top-left,
// top-right, bottom-left, bottom-right.
func checkQuadrants(t *testing.T, pb uintptr, w, h int, want [4]rgb) {
	t.Helper()
	pts := [4][2]int{{w / 4, h / 4}, {3 * w / 4, h / 4}, {w / 4, 3 * h / 4}, {3 * w / 4, 3 * h / 4}}
	names := [4]string{"top-left", "top-right", "bottom-left", "bottom-right"}
	for i, p := range pts {
		c, gw, gh := pixel(t, pb, p[0], p[1])
		if gw != w || gh != h {
			t.Fatalf("buffer is %dx%d, want %dx%d", gw, gh, w, h)
		}
		if !near(c, want[i]) {
			t.Errorf("%s = %v, want %v", names[i], c, want[i])
		}
	}
}

// waitFor polls cond for up to 10 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
