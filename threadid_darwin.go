//go:build darwin && mediakit_trace

package mediakit

import "github.com/ebitengine/purego"

var pthreadSelf func() uintptr

func init() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&pthreadSelf, lib, "pthread_self")
}

func threadID() uintptr { return pthreadSelf() }
