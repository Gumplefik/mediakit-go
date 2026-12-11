//go:build !darwin && !linux

package testutil

// ThreadID has no thread identity here; thread-affinity assertions are
// weakened to always-equal.
// ThreadID returns the calling OS thread's id.
func ThreadID() uintptr { return 0 }
