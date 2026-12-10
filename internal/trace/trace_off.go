//go:build !mediakit_trace

package trace

func Call(fn string, args ...any) {}

func SetThreadRole(role string) {}

func ClearThreadRole() {}
