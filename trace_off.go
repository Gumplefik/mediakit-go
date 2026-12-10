//go:build !mediakit_trace

package mediakit

func trace(fn string, args ...any) {}

func setThreadRole(role string) {}

func clearThreadRole() {}
