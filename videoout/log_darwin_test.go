package videoout

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recorder is a slog.Handler that keeps every record.
type recorder struct {
	mu   sync.Mutex
	recs []string
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler       { return r }
func (r *recorder) WithGroup(string) slog.Handler            { return r }
func (r *recorder) Handle(_ context.Context, rec slog.Record) error {
	var b strings.Builder
	b.WriteString(rec.Level.String() + " " + rec.Message)
	rec.Attrs(func(a slog.Attr) bool {
		b.WriteString(" " + a.Key + "=" + a.Value.String())
		return true
	})
	r.mu.Lock()
	r.recs = append(r.recs, b.String())
	r.mu.Unlock()
	return nil
}

func (r *recorder) contains(parts ...string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
next:
	for _, rec := range r.recs {
		for _, p := range parts {
			if !strings.Contains(rec, p) {
				continue next
			}
		}
		return true
	}
	return false
}

// The logger hears what videoout does: the library, the renderer and GPU,
// a fallback with its cause, Close.
func TestLogging(t *testing.T) {
	rec := &recorder{}
	e := newOutEnv(t)
	if err := e.open(Options{Logger: slog.New(rec)}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.l.failOn("renderRender:opengl", e.l.count("renderRender:opengl")+1, -1)
	e.o.SetSize(66, 50)
	waitFor(t, "fallback", func() bool { return e.o.Path() == PathSW })
	for _, parts := range [][]string{
		{"INFO", "opening", "libmpv=/"},
		{"INFO", "HW renderer created", "gpu="},
		{"WARN", "render failed", "mpv_render_context_render(opengl)"},
		{"WARN", "falling back to SW", "err="},
		{"INFO", "SW renderer created"},
	} {
		waitFor(t, strings.Join(parts, " "), func() bool { return rec.contains(parts...) })
	}
	e.finish()
	waitFor(t, "close log", func() bool { return rec.contains("INFO", "closed") })
}

type callbackHandler struct {
	slog.Handler
	onRecord func(slog.Record)
}

func (h callbackHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h callbackHandler) Handle(_ context.Context, rec slog.Record) error {
	h.onRecord(rec)
	return nil
}

func TestLoggerCanCloseOutput(t *testing.T) {
	for _, message := range []string{"videoout: render failed", "videoout: HW path failed, falling back to SW"} {
		t.Run(message, func(t *testing.T) {
			e := newOutEnv(t)
			closed := make(chan struct{})
			var once sync.Once
			handler := callbackHandler{Handler: slog.DiscardHandler, onRecord: func(rec slog.Record) {
				if rec.Message == message {
					once.Do(func() { e.o.Close(); close(closed) })
				}
			}}
			if err := e.open(Options{Logger: slog.New(handler)}); err != nil {
				t.Fatal(err)
			}
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			e.n.release(e.waitFrame(64, 48))
			e.l.failOn("renderRender:opengl", e.l.count("renderRender:opengl")+1, -1)
			e.o.SetSize(66, 50)
			awaitSignal(t, closed, "Close from the log handler")
			e.finish()
		})
	}
}

// Records queued before Close still reach a slow handler: the failure that
// made the host close is the one record it must not lose.
func TestCloseKeepsLogBacklog(t *testing.T) {
	e := newOutEnv(t)
	rec := &recorder{}
	slow := callbackHandler{Handler: slog.DiscardHandler, onRecord: func(r slog.Record) {
		time.Sleep(20 * time.Millisecond)
		rec.Handle(context.Background(), r)
	}}
	closed := make(chan struct{})
	opt := Options{Logger: slog.New(slow), OnPathChange: func(p Path, _ error) {
		if p == PathNone {
			e.o.Close()
			close(closed)
		}
	}}
	if err := e.open(opt); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.l.failOn("createPixelBuffer", e.l.count("createPixelBuffer")+1, -1)
	e.o.SetSize(66, 50)
	awaitSignal(t, closed, "Close from OnPathChange(PathNone)")
	for _, parts := range [][]string{{"ERROR", "no renderer left"}, {"INFO", "closed"}} {
		waitFor(t, strings.Join(parts, " "), func() bool { return rec.contains(parts...) })
	}
	e.finish()
}

func TestCloseDoesNotWaitForLogger(t *testing.T) {
	e := newOutEnv(t)
	entered, resume, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(resume)
	handler := callbackHandler{Handler: slog.DiscardHandler, onRecord: func(rec slog.Record) {
		if rec.Message == "videoout: SW renderer created" {
			close(entered)
			<-resume
		}
	}}
	opened := make(chan struct{})
	var err error
	go func() {
		err = e.open(Options{Mode: ModeSWOnly, Logger: slog.New(handler)})
		close(opened)
	}()
	awaitSignal(t, entered, "blocking log handler")
	awaitSignal(t, opened, "Open while handler is blocked")
	if err != nil {
		t.Fatal(err)
	}
	go func() { e.o.Close(); close(closed) }()
	awaitSignal(t, closed, "Close while handler is blocked")
	e.finish()
}

// With no Logger, videoout prints nothing. The test runs itself in a child
// process and checks its output.
func TestSilentByDefault(t *testing.T) {
	if os.Getenv("VIDEOOUT_SILENT_CHILD") != "" {
		e := newOutEnv(t)
		if err := e.open(Options{Logger: nil}); err != nil {
			t.Fatal(err)
		}
		load(t, e.h, true, "mediakit", "quadrants.mkv")
		e.n.release(e.waitFrame(64, 48))
		e.l.failOn("renderRender:opengl", e.l.count("renderRender:opengl")+1, -1)
		e.o.SetSize(66, 50)
		waitFor(t, "fallback", func() bool { return e.o.Path() == PathSW })
		e.finish()
		return
	}
	loadForTest(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestSilentByDefault$", "-test.count=1")
	cmd.Env = append(os.Environ(), "VIDEOOUT_SILENT_CHILD=1", "VIDEOOUT_LOG=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "PASS" {
		t.Errorf("output without a Logger:\n%s", got)
	}
}

type levelHandler struct {
	slog.Handler
	min     slog.Level
	handled atomic.Int64
}

func (h *levelHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.min }
func (h *levelHandler) Handle(context.Context, slog.Record) error {
	h.handled.Add(1)
	return nil
}
func (h *levelHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *levelHandler) WithGroup(string) slog.Handler      { return h }

// Records the host's handler would drop are not built or queued.
func TestLogQueueAsksHostEnabled(t *testing.T) {
	host := &levelHandler{Handler: slog.DiscardHandler, min: slog.LevelInfo}
	log, q := newLogQueue(slog.New(host))
	for range 100 {
		log.Debug("videoout: dropped")
	}
	if n := len(q.q.ch); n != 0 {
		t.Errorf("%d disabled records queued", n)
	}
	log.Info("videoout: kept")
	q.stop(false)
	waitFor(t, "enabled record", func() bool { return host.handled.Load() == 1 })
}

// A record logged after stop, through the logger or a derived one, is
// dropped instead of panicking on the closed queue.
func TestLogAfterStop(t *testing.T) {
	host := &levelHandler{Handler: slog.DiscardHandler, min: slog.LevelDebug}
	log, q := newLogQueue(slog.New(host))
	derived := log.With("k", 1).WithGroup("g")
	q.stop(true)
	q.stop(true)
	log.Info("videoout: after stop")
	derived.Warn("videoout: after stop")
	waitFor(t, "closed record", func() bool { return host.handled.Load() == 1 })
}
