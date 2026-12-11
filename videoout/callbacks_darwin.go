package videoout

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"

	"github.com/Gumplefik/mediakit-go/internal/cf"
)

// purego callbacks are never freed, so one of each serves the process.

var (
	getProcAddressOnce sync.Once
	getProcAddressPtr  uintptr

	updateOnce sync.Once
	updatePtr  uintptr
	// updateTargets maps an update callback's context to the function it
	// runs. Go pointers cannot go to C, so the context is an ID.
	updateTargets sync.Map // uintptr -> func()
	updateNextID  atomic.Uintptr
)

// getProcAddress is mpv's OpenGL get_proc_address: OpenGL.framework's
// symbol for name.
func getProcAddress() uintptr {
	getProcAddressOnce.Do(func() {
		getProcAddressPtr = purego.NewCallback(func(ctx, name uintptr) uintptr {
			sym := cf.StringCreateWithCStringPtr(cf.AllocatorDefault(), name, cf.StringEncodingASCII)
			id := cf.StringCreateWithCString("com.apple.opengl", cf.StringEncodingASCII)
			addr := cf.BundleGetFunctionPointerForName(cf.BundleGetBundleWithIdentifier(id), sym)
			cf.Release(id)
			cf.Release(sym)
			return addr
		})
	})
	return getProcAddressPtr
}

// registerUpdate returns the C callback and context for mpv's render update
// callback, which run f on an mpv thread. f must not block or call libmpv.
// unregisterUpdate stops it.
func registerUpdate(f func()) (cb, ctx uintptr) {
	updateOnce.Do(func() {
		updatePtr = purego.NewCallback(func(ctx uintptr) {
			if f, ok := updateTargets.Load(ctx); ok {
				f.(func())()
			}
		})
	})
	ctx = updateNextID.Add(1)
	updateTargets.Store(ctx, f)
	return updatePtr, ctx
}

func unregisterUpdate(ctx uintptr) { updateTargets.Delete(ctx) }
