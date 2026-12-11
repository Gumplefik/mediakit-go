package testutil

import "syscall"

var getCurrentThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")

// ThreadID returns the calling OS thread's id.
func ThreadID() uintptr {
	id, _, _ := getCurrentThreadID.Call()
	return id
}
