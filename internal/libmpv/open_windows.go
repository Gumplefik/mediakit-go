//go:build !darwin && !linux

package libmpv

import "errors"

// openLibrary always fails here: the engine has no video output on this
// platform yet, so libmpv is never loaded.
func openLibrary(path string) (uintptr, error) {
	return 0, errors.New("libmpv loading is not supported on this platform")
}
