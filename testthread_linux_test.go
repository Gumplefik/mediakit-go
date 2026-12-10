package mediakit

import "syscall"

func testThreadID() uintptr { return uintptr(syscall.Gettid()) }
