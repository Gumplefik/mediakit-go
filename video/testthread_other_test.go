//go:build !darwin && !linux

package video

// testThreadID has no thread identity here; thread-affinity assertions are
// weakened to always-equal.
func testThreadID() uintptr { return 0 }
