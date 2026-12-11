package testutil

import "syscall"

// ThreadID returns the calling OS thread's id.
func ThreadID() uintptr { return uintptr(syscall.Gettid()) }
