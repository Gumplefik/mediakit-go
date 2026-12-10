//go:build linux && mediakit_trace

package trace

import "syscall"

func threadID() uintptr { return uintptr(syscall.Gettid()) }
