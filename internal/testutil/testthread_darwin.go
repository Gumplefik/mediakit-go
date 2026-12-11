package testutil

import "github.com/ebitengine/purego"

var testPthreadSelf func() uintptr

func init() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&testPthreadSelf, lib, "pthread_self")
}

// ThreadID returns the calling OS thread's id.
func ThreadID() uintptr { return testPthreadSelf() }
