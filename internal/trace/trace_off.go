//go:build !mediakit_trace

package trace

// Enabled reports whether this build includes trace instrumentation.
const Enabled = false

func Call(fn string, args ...any) {}

func SetThreadRole(role string) {}

func ClearThreadRole() {}
