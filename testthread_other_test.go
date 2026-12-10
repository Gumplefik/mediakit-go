//go:build !darwin && !linux

package mediakit

// testThreadID has no thread identity here; thread-affinity assertions are
// weakened to always-equal.
func testThreadID() uintptr { return 0 }
