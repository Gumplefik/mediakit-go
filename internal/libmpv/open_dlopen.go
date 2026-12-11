//go:build darwin || linux

package libmpv

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
)

func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func closeLibrary(handle uintptr) {
	purego.Dlclose(handle)
}

func lookupSymbol(handle uintptr, name string) (uintptr, error) {
	return purego.Dlsym(handle, name)
}

type dlInfo struct {
	filename uintptr
	base     uintptr
	symbol   uintptr
	address  uintptr
}

var dladdrLookup = sync.OnceValues(func() (func(uintptr, *dlInfo) int32, error) {
	dladdr, err := purego.Dlsym(purego.RTLD_DEFAULT, "dladdr")
	if err != nil {
		return nil, err
	}
	var lookup func(uintptr, *dlInfo) int32
	purego.RegisterFunc(&lookup, dladdr)
	return lookup, nil
})

// libraryPath finds the image containing a symbol rather than relying on the
// path requested from dlopen. The dynamic loader can substitute an image.
func libraryPath(symbol uintptr) (string, error) {
	lookup, err := dladdrLookup()
	if err != nil {
		return "", err
	}
	var info dlInfo
	if lookup(symbol, &info) == 0 || info.filename == 0 {
		return "", errors.New("dladdr could not identify the loaded libmpv")
	}
	return goString(info.filename), nil
}
