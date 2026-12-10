package mediakit

import (
	"os"
	"sync"
)

var (
	exitMu      sync.Mutex
	exitHandler func(code int)
)

// SetExitHandler replaces what upstream's exit(code) does. A nil handler
// restores os.Exit.
//
// Upstream calls exit(1) when an mpv or CGL call fails (MPVHelpers.checkError,
// OpenGLHelpers): on the VideoOutput's worker (TextureHW and TextureSW
// creation, render context creation) and on main (TextureSW.initMPV, which
// runs there). The handler must not return normally: the caller carries on
// as if exit had not been called, and its state is then undefined. A handler
// that must not end the process can end the calling goroutine with
// runtime.Goexit instead.
func SetExitHandler(f func(code int)) {
	exitMu.Lock()
	exitHandler = f
	exitMu.Unlock()
}

func exit(code int) {
	exitMu.Lock()
	f := exitHandler
	exitMu.Unlock()
	if f == nil {
		f = os.Exit
	}
	f(code)
}
