//go:build mediakit_trace && !darwin && !linux && !windows

package trace

// threadID has no per-thread identity here; all threads share one role.
func threadID() uintptr { return 0 }
