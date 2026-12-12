package videoout

import (
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// outEnv is an Output on a real mpv handle, with a ledger.
type outEnv struct {
	t      *testing.T
	h      libmpv.Handle
	l      *ledger
	n      *natives
	o      *Output
	frames atomic.Int64

	mu    sync.Mutex
	paths []pathEvent
}

func newOutEnv(t *testing.T) *outEnv {
	t.Helper()
	e := &outEnv{t: t, h: newHandle(t), l: newLedger()}
	e.n = e.l.instrument(realNatives())
	return e
}

func (e *outEnv) open(opt Options) error {
	if opt.Logger == nil && os.Getenv("VIDEOOUT_SILENT_CHILD") == "" {
		opt.Logger = testLogger()
	}
	userFrame, userPath := opt.OnFrame, opt.OnPathChange
	opt.OnFrame = func() {
		e.frames.Add(1)
		if userFrame != nil {
			userFrame()
		}
	}
	opt.OnPathChange = func(p Path, err error) {
		e.mu.Lock()
		e.paths = append(e.paths, pathEvent{p, err})
		e.mu.Unlock()
		if userPath != nil {
			userPath(p, err)
		}
	}
	var err error
	e.o, err = open(e.h, opt, e.n)
	return err
}

// waitFrame waits for a frame of w x h after now and returns it retained.
func (e *outEnv) waitFrame(w, h int) uintptr {
	e.t.Helper()
	var pb uintptr
	waitFor(e.t, "a frame", func() bool {
		if pb != 0 {
			e.n.release(pb)
		}
		pb = e.o.CopyPixelBuffer()
		if pb == 0 {
			return false
		}
		_, gw, gh := pixel(e.t, pb, 0, 0)
		return gw == w && gh == h
	})
	return pb
}

func (e *outEnv) pathEvents() []pathEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]pathEvent(nil), e.paths...)
}

// finish closes the Output, destroys mpv and checks the ledger.
func (e *outEnv) finish() {
	e.t.Helper()
	if e.o != nil {
		e.o.Close()
	}
	e.h.TerminateDestroy()
	e.l.assertNoLeaks(e.t)
}

func TestOutputPaths(t *testing.T) {
	for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
		want := map[Mode]Path{ModeHWOnly: PathHW, ModeSWOnly: PathSW}[mode]
		t.Run(want.String(), func(t *testing.T) {
			e := newOutEnv(t)
			if err := e.open(Options{Mode: mode}); err != nil {
				t.Fatal(err)
			}
			if e.o.Path() != want {
				t.Fatalf("path %v, want %v", e.o.Path(), want)
			}
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			pb := e.waitFrame(64, 48)
			checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
			e.n.release(pb)
			if w, h := e.o.Size(); w != 64 || h != 48 {
				t.Errorf("Size = %dx%d", w, h)
			}
			if e.frames.Load() == 0 {
				t.Error("no OnFrame")
			}
			if n := e.o.Frames(); n == 0 || n < uint64(e.frames.Load()) {
				t.Errorf("Frames = %d with %d OnFrame calls; want at least one a call", n, e.frames.Load())
			}

			// Rotated: upright on both paths.
			load(t, e.h, true, "mediakit", "quadrants_rot90.mp4")
			pb = e.waitFrame(48, 64)
			checkQuadrants(t, pb, 48, 64, [4]rgb{green, white, red, blue})
			e.n.release(pb)

			// A fixed size.
			e.o.SetSize(100, 80)
			pb = e.waitFrame(100, 80)
			e.n.release(pb)
			e.o.SetSize(0, 0)
			e.n.release(e.waitFrame(48, 64))

			hwdec, _ := e.h.GetPropertyString("hwdec")
			if wantHwdec := map[Path]string{PathHW: "videotoolbox", PathSW: "videotoolbox-copy"}[want]; hwdec != wantHwdec {
				t.Errorf("hwdec = %q, want %q", hwdec, wantHwdec)
			}
			e.o.Close()
			if e.o.Path() != PathNone || !errors.Is(e.o.Err(), ErrClosed) {
				t.Errorf("after Close: %v, %v", e.o.Path(), e.o.Err())
			}
			if pb := e.o.CopyPixelBuffer(); pb != 0 {
				t.Error("a frame after Close")
			}
			// Close restored mpv's properties.
			if hwdec, _ := e.h.GetPropertyString("hwdec"); hwdec == "videotoolbox-copy" || hwdec == "videotoolbox" {
				t.Errorf("hwdec not restored: %q", hwdec)
			}
			if rot, _ := e.h.GetPropertyString("video-rotate"); rot == "no" {
				t.Error("video-rotate not restored")
			}
			e.finish()
		})
	}
}

// The HW path cannot be created: Auto uses SW.
func TestOutputFallbackAtOpen(t *testing.T) {
	for _, op := range []string{"choosePixelFormat", "createContext", "renderCreate:opengl", "currentRenderer"} {
		t.Run(op, func(t *testing.T) {
			e := newOutEnv(t)
			e.l.failOn(op, 1, -1)
			if err := e.open(Options{}); err != nil {
				t.Fatal(err)
			}
			if e.o.Path() != PathSW {
				t.Fatalf("path %v", e.o.Path())
			}
			waitFor(t, "startup fallback notification", func() bool { return len(e.pathEvents()) == 1 })
			if ev := e.pathEvents()[0]; ev.p != PathSW || ev.err == nil || !strings.Contains(ev.err.Error(), "hw:") {
				t.Errorf("startup fallback = %+v", ev)
			}
			load(t, e.h, true, "mediakit", "quadrants_rot90.mp4")
			pb := e.waitFrame(48, 64)
			checkQuadrants(t, pb, 48, 64, [4]rgb{green, white, red, blue})
			e.n.release(pb)
			e.finish()
		})
	}
}

func TestOutputFixedSizeAtOpen(t *testing.T) {
	for _, bothFail := range []bool{false, true} {
		name := "SW succeeds"
		if bothFail {
			name = "both fail"
		}
		t.Run(name, func(t *testing.T) {
			e := newOutEnv(t)
			e.l.failOn("createTexture", 1, -1)
			if bothFail {
				// HW gets the first pixel buffer, SW fails on its first.
				e.l.failOn("createPixelBuffer", 2, -1)
			}
			err := e.open(Options{Width: 64, Height: 48})
			if bothFail {
				if !errors.Is(err, ErrNoRenderer) || e.o != nil || !strings.Contains(err.Error(), "hw: resizing") || !strings.Contains(err.Error(), "sw: resizing") {
					t.Fatalf("Open = %p, %v; want both resize errors", e.o, err)
				}
				if len(e.pathEvents()) != 0 {
					t.Errorf("path events on failed Open: %v", e.pathEvents())
				}
			} else {
				if err != nil || e.o.Path() != PathSW {
					t.Fatalf("Open = %p, %v; want SW", e.o, err)
				}
				waitFor(t, "resize fallback notification", func() bool { return len(e.pathEvents()) == 1 })
				if ev := e.pathEvents()[0]; ev.p != PathSW || ev.err == nil || !strings.Contains(ev.err.Error(), "hw: resizing") {
					t.Errorf("resize fallback = %+v", ev)
				}
			}
			e.finish()
		})
	}
}

func TestOutputFailedRuntimeFallbackOnlyReportsFinalPath(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants_rot90.mp4")
	e.n.release(e.waitFrame(48, 64))
	e.l.failOn("createPixelBuffer", e.l.count("createPixelBuffer")+1, -1)
	e.o.SetSize(66, 50)
	waitFor(t, "failed fallback notification", func() bool { return len(e.pathEvents()) > 0 })
	e.o.Close()
	events := e.pathEvents()
	if len(events) != 1 || events[0].p != PathNone || !errors.Is(events[0].err, ErrNoRenderer) ||
		!strings.Contains(events[0].err.Error(), "hw: resizing") || !strings.Contains(events[0].err.Error(), "sw: resizing") {
		t.Errorf("path events = %v; want one terminal event with both resize errors", events)
	}
	// The file stays loaded for the host, with its video track detached.
	if vid, _ := e.h.GetPropertyString("vid"); vid != "no" {
		t.Errorf("vid after failed fallback = %q, want no", vid)
	}
	if path, err := e.h.GetPropertyString("path"); err != nil || path == "" {
		t.Errorf("file unloaded after failed fallback: path %q, %v", path, err)
	}
	e.finish()
}

func TestOutputHWUpdateUsesCurrentContext(t *testing.T) {
	e := newOutEnv(t)
	var hw libmpv.RenderContext // all native hooks run on the render thread
	create, update := e.n.renderCreate, e.n.renderUpdate
	e.n.renderCreate = func(h libmpv.Handle, params []libmpv.RenderParam) (libmpv.RenderContext, int32) {
		r, code := create(h, params)
		if hw == 0 {
			hw = r
		}
		return r, code
	}
	var checked, missing atomic.Int64
	e.n.renderUpdate = func(r libmpv.RenderContext) uint64 {
		if r == hw {
			checked.Add(1)
			if cgl.GetCurrentContext() == 0 {
				missing.Add(1)
			}
		}
		return update(r)
	}
	if err := e.open(Options{Mode: ModeHWOnly}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.finish()
	if checked.Load() == 0 || missing.Load() != 0 {
		t.Errorf("out of %d HW updates, %d had no current context", checked.Load(), missing.Load())
	}
}

func TestOutputHWUpdateBindFailureFallsBack(t *testing.T) {
	e := newOutEnv(t)
	setCurrent := e.n.setCurrentContext
	remaining := 0 // render thread only
	e.n.setCurrentContext = func(ctx uintptr) int32 {
		if ctx != 0 && remaining > 0 {
			remaining--
			return 10004 // kCGLBadContext
		}
		return setCurrent(ctx)
	}
	if err := e.open(Options{}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.o.do(func() { remaining = failLimit })
	e.o.update()
	waitFor(t, "fallback after context bind errors", func() bool { return len(e.pathEvents()) > 0 })
	if ev := e.pathEvents()[0]; ev.p != PathSW || ev.err == nil || !strings.Contains(ev.err.Error(), "CGLSetCurrentContext") {
		t.Errorf("fallback = %+v", ev)
	}
	e.finish()
}

// Every path fails at Open: ErrNoRenderer with both causes, nothing
// leaked, and the player still works.
func TestOutputNoRenderer(t *testing.T) {
	for _, tc := range []struct {
		mode  Mode
		fails []string
		want  []string
	}{
		{ModeAuto, []string{"renderCreate:opengl", "renderCreate:sw"}, []string{"hw:", "sw:"}},
		{ModeHWOnly, []string{"createTextureCache"}, []string{"hw:", "CVOpenGLTextureCacheCreate"}},
		{ModeSWOnly, []string{"renderCreate:sw"}, []string{"sw:"}},
	} {
		t.Run(strings.Join(tc.fails, ","), func(t *testing.T) {
			e := newOutEnv(t)
			for _, op := range tc.fails {
				e.l.failOn(op, 1, -1)
			}
			err := e.open(Options{Mode: tc.mode})
			if !errors.Is(err, ErrNoRenderer) {
				t.Fatalf("err = %v", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("err %q lacks %q", err, w)
				}
			}
			if e.o != nil {
				t.Fatal("an Output with an error")
			}
			// The handle is still usable, with its properties back.
			if hwdec, _ := e.h.GetPropertyString("hwdec"); strings.HasPrefix(hwdec, "videotoolbox") {
				t.Errorf("hwdec left at %q", hwdec)
			}
			e.l.clearFaults()
			if err := e.open(Options{}); err != nil {
				t.Fatalf("Open after a failed Open: %v", err)
			}
			e.finish()
		})
	}
}

// mpv allows one render context per player: a second Output fails for
// real, on both paths.
func TestOutputSecondOpenFails(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{}); err != nil {
		t.Fatal(err)
	}
	o2, err := open(e.h, Options{Logger: testLogger()}, e.n)
	if !errors.Is(err, ErrNoRenderer) || o2 != nil {
		t.Fatalf("second Open: %v, %v", o2, err)
	}
	t.Log(err)
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	pb := e.waitFrame(64, 48)
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	e.n.release(pb)
	e.finish()
}

// The HW path keeps failing while playing: it falls back to SW and the
// picture continues, upright.
func TestOutputRuntimeFallback(t *testing.T) {
	for _, op := range []string{"renderRender:opengl", "clientWaitSync", "currentRenderer", "getError"} {
		for _, pause := range []bool{true, false} {
			name := op + "/playing"
			if pause {
				name = op + "/paused"
			}
			t.Run(name, func(t *testing.T) {
				e := newOutEnv(t)
				if err := e.open(Options{}); err != nil {
					t.Fatal(err)
				}
				load(t, e.h, pause, "mediakit", "quadrants_rot90.mp4")
				e.n.release(e.waitFrame(48, 64))
				if pause {
					if err := e.h.Command("seek", "0.4", "absolute+exact"); err != nil {
						t.Fatal(err)
					}
					waitFor(t, "paused playback position", func() bool {
						pos, err := e.h.GetDouble("time-pos")
						return err == nil && pos >= 0.399 && pos <= 0.401
					})
				}
				before := e.o.frames.count()
				if e.o.Path() != PathHW {
					t.Fatalf("path %v", e.o.Path())
				}
				e.l.failOn(op, e.l.count(op)+1, -1)
				e.o.SetSize(50, 66) // a redraw, for the paused case
				waitFor(t, "fallback", func() bool { return e.o.Path() == PathSW })
				pb := e.waitFrame(50, 66)
				checkQuadrants(t, pb, 50, 66, [4]rgb{green, white, red, blue})
				e.n.release(pb)
				if pause {
					pos, err := e.h.GetDouble("time-pos")
					if err != nil || pos < 0.399 || pos > 0.401 {
						t.Errorf("paused position after fallback = %v, %v, want 0.4 s", pos, err)
					}
				} else {
					count := e.o.frames.count()
					waitFor(t, "continued frames after fallback", func() bool {
						return e.o.frames.count() > count && count > before
					})
				}
				waitFor(t, "OnPathChange", func() bool { return len(e.pathEvents()) == 1 })
				if ev := e.pathEvents()[0]; ev.p != PathSW || ev.err == nil {
					t.Errorf("OnPathChange(%v, %v)", ev.p, ev.err)
				}
				if hwdec, _ := e.h.GetPropertyString("hwdec"); hwdec != "videotoolbox-copy" {
					t.Errorf("hwdec %q after fallback", hwdec)
				}
				e.finish()
			})
		}
	}
}

// The SW path keeps failing: the Output fails, and says so.
func TestOutputRuntimeFailure(t *testing.T) {
	for _, mode := range []Mode{ModeSWOnly, ModeHWOnly} {
		t.Run(map[Mode]string{ModeSWOnly: "sw", ModeHWOnly: "hw"}[mode], func(t *testing.T) {
			e := newOutEnv(t)
			if err := e.open(Options{Mode: mode}); err != nil {
				t.Fatal(err)
			}
			load(t, e.h, false, "mediakit", "quadrants.mkv")
			e.n.release(e.waitFrame(64, 48))
			op := map[Mode]string{ModeSWOnly: "renderRender:sw", ModeHWOnly: "renderRender:opengl"}[mode]
			e.l.failOn(op, e.l.count(op)+1, -1)
			waitFor(t, "failure", func() bool { return e.o.Path() == PathNone })
			if !errors.Is(e.o.Err(), ErrNoRenderer) {
				t.Errorf("Err = %v", e.o.Err())
			}
			waitFor(t, "OnPathChange", func() bool { return len(e.pathEvents()) == 1 })
			if ev := e.pathEvents()[0]; ev.p != PathNone || !errors.Is(ev.err, ErrNoRenderer) {
				t.Errorf("OnPathChange(%v, %v)", ev.p, ev.err)
			}
			if err := e.o.SetGPU(1); !errors.Is(err, ErrNoRenderer) {
				t.Errorf("SetGPU after failure = %v", err)
			}
			e.finish()
		})
	}
}

// The host destroys mpv without Close: the Output lets go in time (mpv
// would abort otherwise) and reports it.
func TestOutputHostDestroysFirst(t *testing.T) {
	for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
		t.Run(map[Mode]string{ModeSWOnly: "sw", ModeHWOnly: "hw"}[mode], func(t *testing.T) {
			e := newOutEnv(t)
			if err := e.open(Options{Mode: mode}); err != nil {
				t.Fatal(err)
			}
			load(t, e.h, false, "mediakit", "quadrants.mkv")
			e.n.release(e.waitFrame(64, 48))
			e.h.TerminateDestroy()
			if e.o.Path() != PathNone || !errors.Is(e.o.Err(), ErrShutdown) {
				t.Errorf("after the host's destroy: %v, %v", e.o.Path(), e.o.Err())
			}
			waitFor(t, "OnPathChange", func() bool { return len(e.pathEvents()) == 1 })
			e.o.Close()
			e.l.assertNoLeaks(t)
		})
	}
}

func TestOutputTerminateOnClose(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{TerminateOnClose: true}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, false, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.o.Close()
	e.l.assertNoLeaks(t)
}

func TestOutputTerminateOnCloseAfterQuit(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{Mode: ModeSWOnly, TerminateOnClose: true}); err != nil {
		t.Fatal(err)
	}
	held, err := e.h.CreateWeakClient("test-close-after-quit")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if held != 0 {
			held.Destroy()
		}
	}()
	if err := e.h.Command("quit"); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, e.o.controlDone, "mpv shutdown event")
	if !errors.Is(e.o.Err(), ErrShutdown) {
		t.Fatalf("Err after quit = %v, want ErrShutdown", e.o.Err())
	}
	closed := make(chan struct{})
	go func() { e.o.Close(); close(closed) }()
	awaitSignal(t, e.o.notifier.quit, "Close reaching handle teardown")
	select {
	case <-closed:
		t.Fatal("Close returned before mpv's remaining weak client was destroyed")
	case <-time.After(100 * time.Millisecond):
	}
	held.Destroy()
	held = 0
	awaitSignal(t, closed, "owned mpv handle destroyed")
	e.l.assertNoLeaks(t)
}

// Close from OnFrame, from OnPathChange, and many at once.
func TestOutputCloseAnywhere(t *testing.T) {
	t.Run("OnFrame", func(t *testing.T) {
		e := newOutEnv(t)
		closed := make(chan struct{})
		var once sync.Once
		err := e.open(Options{OnFrame: func() {
			once.Do(func() { e.o.Close(); close(closed) })
		}})
		if err != nil {
			t.Fatal(err)
		}
		load(t, e.h, false, "mediakit", "quadrants.mkv")
		select {
		case <-closed:
		case <-time.After(10 * time.Second):
			t.Fatal("no frame")
		}
		e.finish()
	})
	t.Run("OnPathChange", func(t *testing.T) {
		e := newOutEnv(t)
		closed := make(chan struct{})
		err := e.open(Options{Mode: ModeSWOnly, OnPathChange: func(Path, error) {
			e.o.Close()
			close(closed)
		}})
		if err != nil {
			t.Fatal(err)
		}
		load(t, e.h, false, "mediakit", "quadrants.mkv")
		e.n.release(e.waitFrame(64, 48))
		e.l.failOn("renderRender:sw", 1, -1)
		select {
		case <-closed:
		case <-time.After(10 * time.Second):
			t.Fatal("no OnPathChange")
		}
		e.finish()
	})
	t.Run("concurrent", func(t *testing.T) {
		e := newOutEnv(t)
		if err := e.open(Options{}); err != nil {
			t.Fatal(err)
		}
		load(t, e.h, false, "mediakit", "quadrants.mkv")
		e.n.release(e.waitFrame(64, 48))
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(3)
			go func() { defer wg.Done(); e.o.Close() }()
			go func() { defer wg.Done(); e.o.SetGPU(0) }()
			go func() {
				defer wg.Done()
				if pb := e.o.CopyPixelBuffer(); pb != 0 {
					e.n.release(pb)
				}
			}()
		}
		wg.Wait()
		if err := e.o.SetGPU(0); !errors.Is(err, ErrClosed) {
			t.Errorf("SetGPU after Close = %v", err)
		}
		e.finish()
	})
}

func TestOutputConcurrentCloseFromCallback(t *testing.T) {
	for _, callback := range []string{"frame", "path"} {
		t.Run(callback, func(t *testing.T) {
			e := newOutEnv(t)
			entered, resume := make(chan struct{}), make(chan struct{})
			inside, outside := make(chan struct{}), make(chan struct{})
			call := func() {
				close(entered)
				<-resume
				e.o.Close()
				close(inside)
			}
			opt := Options{Mode: ModeSWOnly}
			if callback == "frame" {
				opt.OnFrame = call
			} else {
				opt.OnPathChange = func(Path, error) { call() }
			}
			if err := e.open(opt); err != nil {
				t.Fatal(err)
			}
			if callback == "frame" {
				e.o.notifyFrame()
			} else {
				e.o.notifyPath(PathSW, nil)
			}
			awaitSignal(t, entered, "callback entry")
			go func() { e.o.Close(); close(outside) }()
			awaitSignal(t, e.o.notifier.quit, "external Close requesting notifier stop")
			close(resume)
			awaitSignal(t, inside, "Close in callback")
			awaitSignal(t, outside, "external Close")
			e.finish()
		})
	}
}

func awaitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// A frame the host holds outlives Close and mpv.
func TestOutputFrameOutlivesClose(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	pb := e.waitFrame(64, 48)
	e.o.Close()
	e.h.TerminateDestroy()
	checkQuadrants(t, pb, 64, 48, [4]rgb{red, green, blue, white})
	e.n.release(pb)
	e.l.assertNoLeaks(t)
}

// Buffers of the new size cannot be made: HW falls back, SW fails.
func TestOutputResizeFailure(t *testing.T) {
	e := newOutEnv(t)
	if err := e.open(Options{}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.l.failOn("createTexture", e.l.count("createTexture")+1, -1)
	e.o.SetSize(70, 50)
	waitFor(t, "fallback", func() bool { return e.o.Path() == PathSW })
	e.n.release(e.waitFrame(70, 50))
	e.l.failOn("createPixelBuffer", e.l.count("createPixelBuffer")+1, -1)
	e.o.SetSize(72, 52)
	waitFor(t, "failure", func() bool { return e.o.Path() == PathNone })
	waitFor(t, "OnPathChange", func() bool { return len(e.pathEvents()) == 2 })
	if ev := e.pathEvents(); ev[0].p != PathSW || ev[1].p != PathNone {
		t.Errorf("path events %v", ev)
	}
	e.finish()
}

func TestHWFrameContextScope(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	defer e.finish()
	e.th.do(func() {
		o := &Output{r: e.r, log: testLogger()}
		bind := e.n.setCurrentContext
		var calls []uintptr
		e.n.setCurrentContext = func(ctx uintptr) int32 {
			calls = append(calls, ctx)
			return bind(ctx)
		}
		var flags uint64
		e.n.renderUpdate = func(libmpv.RenderContext) uint64 {
			if cgl.GetCurrentContext() != e.r.ctx {
				t.Error("update on wrong context")
			}
			return flags
		}
		draws := 0
		draw := e.n.renderRender
		e.n.renderRender = func(ctx libmpv.RenderContext, params []libmpv.RenderParam) int32 {
			draws++
			if cgl.GetCurrentContext() != e.r.ctx {
				t.Error("render on wrong context")
			}
			return draw(ctx, params)
		}
		check := func(stage string, want int) {
			calls = nil
			draws = 0
			o.renderFrame()
			if len(calls) != 2 || calls[0] != e.r.ctx || calls[1] != 0 || cgl.GetCurrentContext() != 0 || draws != want {
				t.Errorf("%s: bindings %v, draws %d, want one pair and %d draws", stage, calls, draws, want)
			}
		}
		check("empty", 0)
		flags = libmpv.UpdateFrame
		check("skip", 1)
		if err := e.r.resize(64, 48, 0); err != nil {
			t.Error(err)
			return
		}
		check("draw", 1)
		e.l.failOn("renderRender:opengl", e.l.count("renderRender:opengl")+1, 1)
		check("failure", 1)
		if o.fails != 1 || o.retry == nil {
			t.Error("render error did not arm a retry")
		}
	})
}
