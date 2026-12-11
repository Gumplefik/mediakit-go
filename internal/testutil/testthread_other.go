//go:build !darwin && !linux && !windows

package testutil

// ThreadID has no thread identity here; thread-affinity assertions are
// weakened to always-equal.
func ThreadID() uintptr { return 0 }
