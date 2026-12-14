package videoout

import (
	"sync"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/cgl"
)

func TestFencePolling(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	defer e.finish()
	flush, wait := e.n.flush, e.n.clientWaitSync
	var flushes, calls int
	var first, last time.Time
	e.n.flush = func() { flushes++; flush() }
	e.n.clientWaitSync = func(s uintptr, timeout uint64) uint32 {
		calls++
		if calls == 1 {
			first = time.Now()
		}
		last = time.Now()
		if timeout != 0 || flushes != 1 || e.fr.count() != 0 {
			t.Errorf("timeout=%d flushes=%d published=%d", timeout, flushes, e.fr.count())
		}
		if calls <= 3 {
			return cgl.TIMEOUT_EXPIRED
		}
		return wait(s, timeout)
	}
	var err error
	e.th.do(func() {
		if err = e.r.resize(64, 48, 0); err == nil {
			err = e.draw()
		}
	})
	// The first timeout gets one early retry. Further timeouts must still
	// yield for a full interval so a slow GPU does not cause a busy loop.
	minWait := firstFencePollDelay + 2*fencePollInterval
	if err != nil || calls < 4 || last.Sub(first) < minWait || e.fr.count() != 1 {
		t.Fatalf("draw=%v calls=%d waited=%v frames=%d", err, calls, last.Sub(first), e.fr.count())
	}
}

func TestFenceTimeout(t *testing.T) {
	e := newHWEnv(t)
	if err := e.create(0); err != nil {
		t.Fatal(err)
	}
	defer e.finish()
	calls := 0
	e.n.clientWaitSync = func(uintptr, uint64) uint32 { calls++; return cgl.TIMEOUT_EXPIRED }
	var err error
	var elapsed time.Duration
	e.th.do(func() {
		if err = e.r.resize(64, 48, 0); err != nil {
			return
		}
		start := time.Now()
		err = e.draw()
		elapsed = time.Since(start)
	})
	if err == nil || elapsed < time.Second || elapsed > 2*time.Second || calls < 2 || calls > 1100 || e.fr.count() != 0 {
		t.Fatalf("draw=%v elapsed=%v polls=%d frames=%d", err, elapsed, calls, e.fr.count())
	}
}

func TestCloseDuringFenceWait(t *testing.T) {
	e := newOutEnv(t)
	defer e.finish()
	entered := make(chan struct{})
	signal := sync.OnceFunc(func() { close(entered) })
	e.n.clientWaitSync = func(uintptr, uint64) uint32 { signal(); return cgl.TIMEOUT_EXPIRED }
	if err := e.open(Options{Mode: ModeHWOnly}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, false, "mediakit", "quadrants.mkv")
	awaitSignal(t, entered, "pending fence")
	start := time.Now()
	e.o.Close()
	if elapsed := time.Since(start); elapsed >= 750*time.Millisecond || e.o.Frames() != 0 {
		t.Fatalf("Close took %v, published %d frames", elapsed, e.o.Frames())
	}
}
