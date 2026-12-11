// Package dispatch holds the main-queue stand-in and the ported Worker.
package dispatch

import (
	"bytes"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// Dispatcher stands in for DispatchQueue.main.
type Dispatcher interface {
	Async(func())
	Sync(func())
}

// SerialQueue stands in for DispatchQueue.main: one OS-thread-locked
// goroutine running jobs in FIFO order. It is not an upstream port.
type SerialQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	jobs   []func()
	closed bool
	gid    atomic.Uint64
	done   chan struct{}
}

// NewSerialQueue starts the queue goroutine.
func NewSerialQueue() *SerialQueue {
	q := &SerialQueue{done: make(chan struct{})}
	q.cond = sync.NewCond(&q.mu)
	started := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		trace.SetThreadRole("main")
		defer trace.ClearThreadRole()
		q.gid.Store(goroutineID())
		close(started)
		defer close(q.done)
		for {
			q.mu.Lock()
			for len(q.jobs) == 0 && !q.closed {
				q.cond.Wait()
			}
			if len(q.jobs) == 0 {
				q.mu.Unlock()
				return
			}
			f := q.jobs[0]
			q.jobs = q.jobs[1:]
			q.mu.Unlock()
			f()
		}
	}()
	<-started
	return q
}

// Async enqueues f. After Close it is dropped.
func (q *SerialQueue) Async(f func()) {
	q.mu.Lock()
	if !q.closed {
		q.jobs = append(q.jobs, f)
	}
	q.mu.Unlock()
	q.cond.Signal()
}

// Sync runs f on the queue and blocks until it has run. Called from the
// queue's own goroutine it runs f inline (as dispatch_sync would deadlock).
// After Close it returns without running f.
func (q *SerialQueue) Sync(f func()) {
	if goroutineID() == q.gid.Load() {
		f()
		return
	}
	done := make(chan struct{})
	q.Async(func() {
		defer close(done)
		f()
	})
	select {
	case <-done:
	case <-q.done:
		// closed before f ran
	}
}

// Close lets already queued jobs finish, stops the goroutine and waits for
// it. It must not be called from the queue itself.
func (q *SerialQueue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
	<-q.done
}

// goroutineID parses the current goroutine's id from its stack header.
func goroutineID() uint64 {
	var buf [64]byte
	b := buf[:runtime.Stack(buf[:], false)]
	b = bytes.TrimPrefix(b, []byte("goroutine "))
	if i := bytes.IndexByte(b, ' '); i >= 0 {
		b = b[:i]
	}
	n, _ := strconv.ParseUint(string(b), 10, 64)
	return n
}

// IsCurrent reports whether the caller runs on q's goroutine. It is for
// tests.
func IsCurrent(q *SerialQueue) bool { return goroutineID() == q.gid.Load() }
