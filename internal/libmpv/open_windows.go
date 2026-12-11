//go:build !darwin && !linux

package libmpv

import "errors"

var errLibraryUnsupported = errors.New("libmpv loading is not supported on this platform")

// openLibrary always fails here: the engine has no video output on this
// platform yet, so libmpv is never loaded.
func openLibrary(path string) (uintptr, error) {
	return 0, errLibraryUnsupported
}

func closeLibrary(uintptr) {}

func lookupSymbol(uintptr, string) (uintptr, error) {
	return 0, errLibraryUnsupported
}

func libraryPath(uintptr) (string, error) {
	return "", errLibraryUnsupported
}
