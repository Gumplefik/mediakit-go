package mediakit

import (
	"bytes"
	"log"
	"reflect"
	"strings"
	"testing"
)

func TestSwappableRotation(t *testing.T) {
	m := NewSwappableObjectManager([]string{"A", "B", "C"}, true)
	if _, ok := m.Current(); ok {
		t.Fatal("current must be empty at start")
	}
	wantCur := []string{"A", "B", "C", "A", "B", "C", "A"}
	wantAvail := [][]string{
		{"B", "C"}, {"C", "A"}, {"A", "B"}, {"B", "C"}, {"C", "A"}, {"A", "B"}, {"B", "C"},
	}
	for i := range wantCur {
		o, ok := m.NextAvailable()
		if !ok {
			t.Fatalf("step %d: no available", i)
		}
		m.PushAsReady(o)
		cur, _ := m.Current()
		if cur != wantCur[i] {
			t.Fatalf("step %d: current=%s want %s", i, cur, wantCur[i])
		}
		if !reflect.DeepEqual(m.available, wantAvail[i]) {
			t.Fatalf("step %d: available=%v want %v", i, m.available, wantAvail[i])
		}
		if len(m.ready) != 0 {
			t.Fatalf("step %d: ready=%v", i, m.ready)
		}
	}
}

func TestSwappableEmptyNext(t *testing.T) {
	m := NewSwappableObjectManager[int](nil, true)
	if _, ok := m.NextAvailable(); ok {
		t.Fatal("expected none")
	}
}

func TestSwappableReinit(t *testing.T) {
	m := NewSwappableObjectManager([]int{1, 2, 3}, true)
	o, _ := m.NextAvailable()
	m.PushAsReady(o)
	m.Reinit([]int{7, 8, 9}, true)
	if _, ok := m.Current(); ok {
		t.Fatal("current not cleared")
	}
	if len(m.ready) != 0 || !reflect.DeepEqual(m.available, []int{7, 8, 9}) {
		t.Fatalf("ready=%v available=%v", m.ready, m.available)
	}
}

func TestSwappableCheckArgs(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	const msg = "SwappableObjectManager: require at least two objects to work"

	NewSwappableObjectManager([]int{1}, true)
	if buf.Len() != 0 {
		t.Fatalf("logged with skip: %q", buf.String())
	}
	m := NewSwappableObjectManager([]int{1}, false)
	if !strings.Contains(buf.String(), msg) {
		t.Fatalf("no log from constructor: %q", buf.String())
	}
	buf.Reset()
	m.Reinit([]int{1, 2}, false)
	if buf.Len() != 0 {
		t.Fatalf("logged with two objects: %q", buf.String())
	}
	m.Reinit(nil, false)
	if !strings.Contains(buf.String(), msg) {
		t.Fatalf("no log from reinit: %q", buf.String())
	}
}

func TestSwappableObjectManagerOwned(t *testing.T) {
	m := NewSwappableObjectManager([]int{1, 2, 3}, true)
	a, _ := m.NextAvailable()
	m.PushAsReady(a) // current=1, available=[2,3]
	if got := m.owned(); !reflect.DeepEqual(got, []int{2, 3, 1}) {
		t.Fatalf("owned = %v, want [2 3 1]", got)
	}
	m.Reinit(nil, true)
	if got := m.owned(); len(got) != 0 {
		t.Fatalf("owned after reinit = %v", got)
	}
}

// currentRetaining calls hold with the manager lock held.
func TestSwappableCurrentRetainingHoldsLock(t *testing.T) {
	m := NewSwappableObjectManager([]int{1, 2}, true)
	a, _ := m.NextAvailable()
	m.PushAsReady(a)
	called := false
	got, ok := m.currentRetaining(func(int) {
		called = true
		if m.mu.TryLock() {
			m.mu.Unlock()
			t.Error("hold ran without the manager lock held")
		}
	})
	if !ok || got != 1 || !called {
		t.Fatalf("currentRetaining = %v, %v (called %v), want 1, true, true", got, ok, called)
	}
}
