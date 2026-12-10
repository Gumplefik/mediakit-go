package mediakit

import (
	"sync"
	"testing"
)

func TestARC(t *testing.T) {
	var a arc
	deinits := 0
	a.init(func() { deinits++ })
	a.retain()
	a.release()
	if deinits != 0 {
		t.Fatal("deinit ran with a reference left")
	}
	a.release()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("over-release did not panic")
		}
	}()
	a.release()
}

func TestARCConcurrent(t *testing.T) {
	var a arc
	var mu sync.Mutex
	deinits := 0
	a.init(func() { mu.Lock(); deinits++; mu.Unlock() })
	var wg sync.WaitGroup
	for range 8 {
		a.retain()
		wg.Go(func() {
			for range 1000 {
				a.retain()
				a.release()
			}
			a.release()
		})
	}
	a.release()
	wg.Wait()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
}

func TestARCTryRetain(t *testing.T) {
	var a arc
	deinits := 0
	a.init(func() { deinits++ })
	if !a.tryRetain() {
		t.Fatal("tryRetain failed with a reference held")
	}
	a.release()
	a.release()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
	if a.tryRetain() {
		t.Fatal("tryRetain succeeded after the deinit")
	}
	if deinits != 1 {
		t.Fatalf("deinits after failed tryRetain = %d, want 1", deinits)
	}
}
