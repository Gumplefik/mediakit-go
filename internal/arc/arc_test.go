package arc

import (
	"sync"
	"testing"
)

func TestARC(t *testing.T) {
	var a Ref
	deinits := 0
	a.Init(func() { deinits++ })
	a.Retain()
	a.Release()
	if deinits != 0 {
		t.Fatal("deinit ran with a reference left")
	}
	a.Release()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("over-release did not panic")
		}
	}()
	a.Release()
}

func TestARCConcurrent(t *testing.T) {
	var a Ref
	var mu sync.Mutex
	deinits := 0
	a.Init(func() { mu.Lock(); deinits++; mu.Unlock() })
	var wg sync.WaitGroup
	for range 8 {
		a.Retain()
		wg.Go(func() {
			for range 1000 {
				a.Retain()
				a.Release()
			}
			a.Release()
		})
	}
	a.Release()
	wg.Wait()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
}

func TestARCTryRetain(t *testing.T) {
	var a Ref
	deinits := 0
	a.Init(func() { deinits++ })
	if !a.TryRetain() {
		t.Fatal("tryRetain failed with a reference held")
	}
	a.Release()
	a.Release()
	if deinits != 1 {
		t.Fatalf("deinits = %d, want 1", deinits)
	}
	if a.TryRetain() {
		t.Fatal("tryRetain succeeded after the deinit")
	}
	if deinits != 1 {
		t.Fatalf("deinits after failed tryRetain = %d, want 1", deinits)
	}
}
