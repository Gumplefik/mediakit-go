//go:build windows && mediakit_trace

package trace

import "syscall"

var procGetCurrentThreadId = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")

func threadID() uintptr {
	r, _, _ := procGetCurrentThreadId.Call()
	return r
}
