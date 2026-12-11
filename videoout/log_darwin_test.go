package videoout

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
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

func (r *recorder) find(t *testing.T, parts ...string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
next:
	for _, rec := range r.recs {
		for _, p := range parts {
			if !strings.Contains(rec, p) {
				continue next
			}
		}
		return
	}
	t.Errorf("no log record with %q in:\n%s", parts, strings.Join(r.recs, "\n"))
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
	e.finish()

	rec.find(t, "INFO", "opening", "libmpv=/")
	rec.find(t, "INFO", "HW renderer created", "gpu=")
	rec.find(t, "WARN", "render failed", "mpv_render_context_render(opengl)")
	rec.find(t, "WARN", "falling back to SW", "err=")
	rec.find(t, "INFO", "SW renderer created")
	rec.find(t, "INFO", "closed")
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
