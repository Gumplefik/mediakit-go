package dispatch

import (
	"sync"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

var _ Dispatcher = (*SerialQueue)(nil)

func TestSerialQueueOrderAndThread(t *testing.T) {
	q := NewSerialQueue()
	var mu sync.Mutex
	var order []int
	var tids []uintptr
	for i := 0; i < 50; i++ {
		i := i
		q.Async(func() {
			mu.Lock()
			order = append(order, i)
			tids = append(tids, testutil.ThreadID())
			mu.Unlock()
		})
	}
	q.Sync(func() {}) // barrier
	q.Close()
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 50 {
		t.Fatalf("ran %d", len(order))
	}
	for i := range order {
		if order[i] != i || tids[i] != tids[0] {
			t.Fatalf("i=%d order=%d", i, order[i])
		}
	}
}

func TestSerialQueueSyncBlocks(t *testing.T) {
	q := NewSerialQueue()
	defer q.Close()
	ran := false
	q.Sync(func() { ran = true })
	if !ran {
		t.Fatal("Sync returned before f ran")
	}
}

func TestSerialQueueSyncInline(t *testing.T) {
	q := NewSerialQueue()
	defer q.Close()
	var inner, outer uintptr
	nested := false
	q.Sync(func() {
		outer = testutil.ThreadID()
		q.Sync(func() { // would deadlock if not inline
			inner = testutil.ThreadID()
			nested = true
		})
	})
	if !nested || inner != outer {
		t.Fatalf("nested=%v inner=%d outer=%d", nested, inner, outer)
	}
}

func TestSerialQueueSyncFromAsyncOrder(t *testing.T) {
	q := NewSerialQueue()
	defer q.Close()
	var order []string
	q.Async(func() {
		order = append(order, "a")
		q.Async(func() { order = append(order, "c") })
		q.Sync(func() { order = append(order, "b") }) // inline, before c
	})
	q.Sync(func() {}) // a done; c is queued ahead of the next barrier
	q.Sync(func() {})
	if len(order) != 3 || order[0] != "a" || order[1] != "b" || order[2] != "c" {
		t.Fatalf("order=%v", order)
	}
}
