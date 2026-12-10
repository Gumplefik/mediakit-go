//go:build linux && mediakit_trace

package mediakit

import "syscall"

func threadID() uintptr { return uintptr(syscall.Gettid()) }
