package mediakit

import "sync/atomic"

// arc stands in for ARC's strong reference count of a Swift class instance.
// Embed it, call init with the deinit (plus the releases ARC does after it),
// and pair every strong reference with retain/release. The deinit runs on
// whichever thread drops the last reference, as in Swift. It is not an
// upstream port.
type arc struct {
	count  atomic.Int64
	deinit func()
}

// init sets the count to 1: the reference held by whoever created the object.
func (a *arc) init(deinit func()) {
	a.deinit = deinit
	a.count.Store(1)
}

// retain adds a strong reference.
func (a *arc) retain() { a.count.Add(1) }

// release drops a strong reference and runs the deinit at zero.
func (a *arc) release() {
	n := a.count.Add(-1)
	if n == 0 {
		a.deinit()
	} else if n < 0 {
		panic("mediakit: arc released more times than retained")
	}
}

// tryRetain is the load of a weak reference (guard let that = self): it adds
// a strong reference and returns true, or returns false once the count has
// reached zero (the deinit ran or is running).
func (a *arc) tryRetain() bool {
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
