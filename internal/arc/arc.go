// Package arc stands in for Swift's automatic reference counting.
package arc

import "sync/atomic"

// Ref stands in for ARC's strong reference count of a Swift class instance.
// Keep one in the object, call Init with the deinit (plus the releases ARC does after it),
// and pair every strong reference with Retain/Release. The deinit runs on
// whichever thread drops the last reference, as in Swift. It is not an
// upstream port.
type Ref struct {
	count  atomic.Int64
	deinit func()
}

// Init sets the count to 1: the reference held by whoever created the object.
func (a *Ref) Init(deinit func()) {
	a.deinit = deinit
	a.count.Store(1)
}

// Retain adds a strong reference.
func (a *Ref) Retain() { a.count.Add(1) }

// Release drops a strong reference and runs the deinit at zero.
func (a *Ref) Release() {
	n := a.count.Add(-1)
	if n == 0 {
		a.deinit()
	} else if n < 0 {
		panic("mediakit: arc released more times than retained")
	}
}

// TryRetain is the load of a weak reference (guard let that = self): it adds
// a strong reference and returns true, or returns false once the count has
// reached zero (the deinit ran or is running).
func (a *Ref) TryRetain() bool {
	for {
		n := a.count.Load()
		if n <= 0 {
			return false
		}
		if a.count.CompareAndSwap(n, n+1) {
			return true
		}
	}
}

// Count returns the current strong reference count. It is for tests.
func (a *Ref) Count() int64 { return a.count.Load() }
