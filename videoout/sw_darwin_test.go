package videoout

import (
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// swEnv is an SW renderer on a real mpv handle, with a ledger.
type swEnv struct {
	t  *testing.T
	h  libmpv.Handle
	l  *ledger
	n  *natives
	fr *frames
	th *thread
	r  *swRenderer
}

func newSWEnv(t *testing.T) *swEnv {
	t.Helper()
	e := &swEnv{t: t, h: newHandle(t), l: newLedger(), th: newThread(t)}
	e.n = e.l.instrument(realNatives())
	e.fr = &frames{nat: e.n}
	// As the Output does on the SW path.
	e.h.SetPropertyString("video-rotate", "no")
	e.h.SetPropertyString("hwdec", "videotoolbox-copy")
	return e
}

func (e *swEnv) create() (err error) {
	e.th.do(func() { e.r, err = newSW(e.n, testLogger(), e.fr, e.h, func() {}) })
	return err
}

func (e *swEnv) renderFrame(w, h, rot int) uintptr {
	e.t.Helper()
	var err error
	e.th.do(func() { err = e.r.resize(w, h, rot) })
	if err != nil {
		e.t.Fatal(err)
	}
	before := e.fr.count()
	waitFor(e.t, "a frame", func() bool {
		e.th.do(func() { err = e.r.render() })
		if err != nil && !errors.Is(err, errBusy) {
			e.t.Fatal(err)
		}
		return e.fr.count() > before
	})
	return e.fr.copy()
}

func (e *swEnv) finish() {
	e.t.Helper()
	if e.r != nil {
		e.th.do(e.r.close)
	}
	e.fr.clear()
	e.h.TerminateDestroy()
	e.l.assertNoLeaks(e.t)
}

func TestSWRender(t *testing.T) {
	e := newSWEnv(t)
	if err := e.create(); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	pb := e.renderFrame(64, 48, 0)
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	checkOpaque(t, pb, 64, 48)
	e.n.release(pb)
	e.finish()
}

// A rotated video comes out upright, as on the HW path: the SW path renders
// it unrotated (video-rotate=no) and rotates it on the CPU.
func TestSWRotation(t *testing.T) {
	e := newSWEnv(t)
	if err := e.create(); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	dw, dh, rot := load(t, e.h, true, "mediakit", "quadrants_rot90.mp4")
	if rot != 0 {
		t.Fatalf("video-out-params/rotate = %d with video-rotate=no", rot)
	}
	demux, err := e.h.GetInt64("current-tracks/video/demux-rotation")
	if err != nil || normRotation(demux) != 270 {
		t.Fatalf("demux-rotation = %d, %v; want 270", demux, err)
	}
	// Displayed size is the unrotated one swapped.
	w, h := int(dh), int(dw)
	pb := e.renderFrame(w, h, normRotation(demux))
	checkQuadrants(t, pb, w, h, [4]rgb{green, white, red, blue})
	checkOpaque(t, pb, w, h)
	e.n.release(pb)

	// Back to an unrotated video in the same renderer.
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	pb = e.renderFrame(64, 48, 0)
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	e.n.release(pb)
	e.finish()
}

func checkOpaque(t *testing.T, pb uintptr, w, h int) {
	t.Helper()
	const readOnly = 1
	if code := cv.PixelBufferLockBaseAddress(pb, readOnly); code != 0 {
		t.Fatalf("lock: %d", code)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	base := cv.PixelBufferGetBaseAddress(pb)
	stride := int(cv.PixelBufferGetBytesPerRow(pb))
	for y := range h {
		row := unsafe.Slice((*byte)(unsafe.Add(base, y*stride)), w*4)
		for x := range w {
			if alpha := row[4*x+3]; alpha != 0xff {
				t.Fatalf("alpha at (%d, %d) = %#x, want 0xff", x, y, alpha)
			}
		}
	}
}

func TestSWCreateFails(t *testing.T) {
	e := newSWEnv(t)
	e.l.failOn("renderCreate:sw", 1, -1)
	err := e.create()
	if err == nil || !strings.Contains(err.Error(), "mpv_render_context_create(sw)") {
		t.Fatalf("err = %v", err)
	}
	if e.r != nil {
		t.Fatal("renderer returned with an error")
	}
	e.finish()
}

func TestSWResizeFails(t *testing.T) {
	e := newSWEnv(t)
	if err := e.create(); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.renderFrame(64, 48, 0))
	e.l.failOn("createPixelBuffer", e.l.count("createPixelBuffer")+2, 1)
	var err error
	e.th.do(func() { err = e.r.resize(32, 24, 0) })
	if err == nil {
		t.Fatal("resize succeeded")
	}
	if e.r.w != 64 || e.r.h != 48 || len(e.r.bufs) != buffersPerSize {
		t.Fatalf("after a failed resize: %dx%d, %d buffers", e.r.w, e.r.h, len(e.r.bufs))
	}
	pb := e.renderFrame(64, 48, 0)
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	e.n.release(pb)
	e.finish()
}

func TestSWRenderFailures(t *testing.T) {
	for _, op := range []string{"renderRender:sw", "lockBase", "unlockBase"} {
		t.Run(op, func(t *testing.T) {
			e := newSWEnv(t)
			if err := e.create(); err != nil {
				t.Fatal(err)
			}
			e.h.SetPropertyString("vid", "auto")
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			e.n.release(e.renderFrame(64, 48, 0))
			e.l.failOn(op, e.l.count(op)+1, 1)
			before := e.fr.count()
			var err error
			e.th.do(func() { err = e.r.render() })
			if err == nil || errors.Is(err, errBusy) {
				t.Fatalf("render = %v, want a failure", err)
			}
			if e.fr.count() != before {
				t.Error("a failed frame was published")
			}
			e.th.do(func() { err = e.r.render() })
			if err != nil {
				t.Fatalf("render after the failure: %v", err)
			}
			e.finish()
		})
	}
}

func TestSWBusy(t *testing.T) {
	e := newSWEnv(t)
	if err := e.create(); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	held := []uintptr{e.renderFrame(64, 48, 0)}
	for len(held) < buffersPerSize {
		var err error
		e.th.do(func() { err = e.r.render() })
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, e.fr.copy())
	}
	var err error
	e.th.do(func() { err = e.r.render() })
	if !errors.Is(err, errBusy) {
		t.Fatalf("render with all buffers held = %v, want errBusy", err)
	}
	for _, pb := range held {
		e.n.release(pb)
	}
	e.finish()
}
