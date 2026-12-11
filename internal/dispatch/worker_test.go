package dispatch

import (
	"sync"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

func TestWorkerFIFOOneThread(t *testing.T) {
	w := NewWorker()
	var mu sync.Mutex
	var order []int
	var tids []uintptr
	done := make(chan struct{})
	const n = 100
	for i := 0; i < n; i++ {
		i := i
		w.Enqueue(func() {
			mu.Lock()
			order = append(order, i)
			tids = append(tids, testutil.ThreadID())
			mu.Unlock()
			if i == n-1 {
				close(done)
			}
		})
	}
	<-done
	w.Cancel()
	w.Wait()
	for i := range order {
		if order[i] != i {
			t.Fatalf("order[%d]=%d", i, order[i])
		}
		if tids[i] != tids[0] {
			t.Fatalf("job %d ran on another thread", i)
		}
	}
	if len(order) != n {
		t.Fatalf("ran %d", len(order))
	}
}

func TestWorkerCancelDropsPendingRunningFinishes(t *testing.T) {
	w := NewWorker()
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var ran []string
	w.Enqueue(func() {
		close(started)
		<-release
		mu.Lock()
		ran = append(ran, "running")
		mu.Unlock()
	})
	w.Enqueue(func() { mu.Lock(); ran = append(ran, "queued1"); mu.Unlock() })
	w.Enqueue(func() { mu.Lock(); ran = append(ran, "queued2"); mu.Unlock() })
	<-started
	w.Cancel()
	close(release)

	waited := make(chan struct{})
	go func() { w.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "running" {
		t.Fatalf("ran=%v", ran)
	}
}

func TestWorkerCancelIdle(t *testing.T) {
	w := NewWorker()
	w.Cancel()
	w.Wait()
}
