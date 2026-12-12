package videoout

import (
	"errors"
	"strings"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// hwEnv is an HW renderer on a real mpv handle, with a ledger.
type hwEnv struct {
	t  *testing.T
	h  libmpv.Handle
	l  *ledger
	n  *natives
	fr *frames
	th *thread
	r  *hwRenderer
}

func newHWEnv(t *testing.T) *hwEnv {
	t.Helper()
	e := &hwEnv{t: t, h: newHandle(t), l: newLedger(), th: newThread(t)}
	e.n = e.l.instrument(realNatives())
	e.fr = &frames{nat: e.n}
	return e
}

// create makes the renderer; err is newHW's.
func (e *hwEnv) create(gpu uint64) (err error) {
	e.th.do(func() { e.r, err = newHW(e.n, testLogger(), e.fr, e.h, gpu, func() {}) })
	return err
}

// draw supplies the context normally bound by Output.renderFrame.
func (e *hwEnv) draw() error {
	if err := e.r.makeCurrent(); err != nil {
		return err
	}
	defer e.n.setCurrentContext(0)
	return e.r.render()
}

// renderFrame renders until a frame is published (mpv needs a moment after
// loading) and returns the published pixel buffer, +1 retained.
func (e *hwEnv) renderFrame(w, h int) uintptr {
	e.t.Helper()
	var err error
	e.th.do(func() { err = e.r.resize(w, h, 0) })
	if err != nil {
		e.t.Fatal(err)
	}
	before := e.fr.count()
	waitFor(e.t, "a frame", func() bool {
		e.th.do(func() { err = e.draw() })
		if err != nil && !errors.Is(err, errBusy) {
			e.t.Fatal(err)
		}
		return e.fr.count() > before
	})
	return e.fr.copy()
}

// finish closes everything and checks the ledger.
func (e *hwEnv) finish() {
	e.t.Helper()
	if e.r != nil {
		e.th.do(e.r.close)
	}
	e.fr.clear()
	e.h.TerminateDestroy()
	e.l.assertNoLeaks(e.t)
}

func TestHWRender(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	pb := e.renderFrame(64, 48)
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	e.n.release(pb)
	e.finish()
}

// Every step of creation can fail; nothing leaks and the error says which.
func TestHWCreateFailures(t *testing.T) {
	for _, tc := range []struct{ op, want string }{
		{"choosePixelFormat", "CGLChoosePixelFormat"},
		{"createContext", "CGLCreateContext"},
		{"createTextureCache", "CVOpenGLTextureCacheCreate"},
		{"renderCreate:opengl", "mpv_render_context_create"},
		{"currentRenderer", "software renderer"},
	} {
		t.Run(tc.op, func(t *testing.T) {
			e := newHWEnv(t)
			e.l.failOn(tc.op, 1, -1)
			err := e.create(0)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
			if e.r != nil {
				t.Fatal("renderer returned with an error")
			}
			e.finish()
		})
	}
}

// A second render context on the same core is refused by mpv itself.
func TestHWSecondContextFails(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	var r2 *hwRenderer
	var err error
	e.th.do(func() { r2, err = newHW(e.n, testLogger(), e.fr, e.h, 0, func() {}) })
	if err == nil || r2 != nil {
		t.Fatalf("second renderer: %v, %v", r2, err)
	}
	e.finish()
}

func TestHWResizeFailures(t *testing.T) {
	for _, op := range []string{"createPixelBuffer", "createTexture", "checkFramebufferStatus", "getError"} {
		t.Run(op, func(t *testing.T) {
			e := newHWEnv(t)
			if err := e.create(0); err != nil {
				t.Fatal(err)
			}
			e.h.SetPropertyString("vid", "auto")
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			e.n.release(e.renderFrame(64, 48))

			// The second buffer of the next size fails.
			e.l.failOn(op, e.l.count(op)+2, 1)
			var err error
			e.th.do(func() { err = e.r.resize(32, 24, 0) })
			if err == nil {
				t.Fatal("resize succeeded")
			}
			// The old buffers are still there and work.
			if e.r.w != 64 || e.r.h != 48 || len(e.r.bufs) != buffersPerSize {
				t.Fatalf("after a failed resize: %dx%d, %d buffers", e.r.w, e.r.h, len(e.r.bufs))
			}
			pb := e.renderFrame(64, 48)
			checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
			e.n.release(pb)
			e.finish()
		})
	}
}

func TestHWRenderFailures(t *testing.T) {
	for _, op := range []string{"renderRender:opengl", "getError", "clientWaitSync", "currentRenderer"} {
		t.Run(op, func(t *testing.T) {
			e := newHWEnv(t)
			if err := e.create(0); err != nil {
				t.Fatal(err)
			}
			e.h.SetPropertyString("vid", "auto")
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			e.n.release(e.renderFrame(64, 48))

			e.l.failOn(op, e.l.count(op)+1, 1)
			before := e.fr.count()
			var err error
			e.th.do(func() { err = e.draw() })
			if err == nil || errors.Is(err, errBusy) {
				t.Fatalf("render = %v, want a failure", err)
			}
			if e.fr.count() != before {
				t.Error("a failed frame was published")
			}
			e.th.do(func() { err = e.draw() })
			if err != nil {
				t.Fatalf("render after the failure: %v", err)
			}
			e.finish()
		})
	}
}

// Consumers holding every buffer make render skip, not fail or overwrite.
func TestHWBusy(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	var held []uintptr
	held = append(held, e.renderFrame(64, 48))
	for len(held) < buffersPerSize {
		var err error
		e.th.do(func() { err = e.draw() })
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, e.fr.copy())
	}
	var err error
	e.th.do(func() { err = e.draw() })
	if !errors.Is(err, errBusy) {
		t.Fatalf("render with all buffers held = %v, want errBusy", err)
	}
	for _, pb := range held {
		e.n.release(pb)
	}
	e.th.do(func() { err = e.draw() })
	if err != nil {
		t.Fatalf("render after release: %v", err)
	}
	e.finish()
}

// Rendering moves between GPUs and keeps working.
func TestHWSetGPU(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	e.h.SetPropertyString("vid", "auto")
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.renderFrame(64, 48))
	var gpus []rendererInfo
	for _, ri := range e.r.renderers {
		if ri.Accelerated && ri.RegistryID != 0 {
			gpus = append(gpus, ri)
		}
	}
	t.Logf("%d GPUs", len(gpus))
	for round := 0; round < 2; round++ {
		for _, g := range gpus {
			var err error
			e.th.do(func() { err = e.r.setGPU(g.RegistryID) })
			if err != nil {
				t.Fatal(err)
			}
			pb := e.renderFrame(64, 48)
			checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
			e.n.release(pb)
			if e.r.current != g.ID&0x00FE7F00 {
				t.Errorf("rendering on %#x, want %#x", e.r.current, g.ID)
			}
		}
	}
	var err error
	e.th.do(func() { err = e.r.setGPU(0xdead) })
	if err == nil {
		t.Error("setGPU of an unknown registry ID succeeded")
	}
	// An unknown GPU at creation is not fatal.
	e.finish()
	e2 := newHWEnv(t)
	if err := e2.create(0xdead); err != nil {
		t.Fatalf("create with an unknown GPU: %v", err)
	}
	e2.finish()
}

// Each resize leaves no IOSurface held: layer 1 keeps one per stale buffer
// in the texture cache until the texture closes.
func TestHWResizeReleasesSurfaces(t *testing.T) {
	for _, flush := range []bool{true, false} {
		name := "flush"
		if !flush {
			name = "noflush" // shows the test detects the leak
		}
		t.Run(name, func(t *testing.T) {
			e := newHWEnv(t)
			if !flush {
				e.n.flushTextureCache = func(uintptr) {}
			}
			if err := e.create(0); err != nil {
				t.Fatal(err)
			}
			e.h.SetPropertyString("vid", "auto")
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			var old []uintptr
			for i := 0; i < 20; i++ {
				w, h := 64+16*(i%5), 48+8*(i%7)
				old = append(old, e.renderFrame(w, h))
			}
			e.n.release(e.renderFrame(320, 240)) // every old size is stale now
			held := 0
			for _, pb := range old {
				// The pixel buffer itself counts as one use of its
				// IOSurface; the texture cache adds one while it holds it.
				if testutil.IOSurfaceUseCount(pb) > 1 || e.n.retainCount(pb) > 1 {
					held++
				}
				e.n.release(pb)
			}
			if flush && held > 0 {
				t.Errorf("%d of %d stale buffers still held after resize", held, len(old))
			}
			if !flush && held == 0 {
				t.Error("without flushing, no stale buffer was held: the check cannot see the leak")
			}
			t.Logf("held: %d of %d", held, len(old))
			e.finish()
		})
	}
}
