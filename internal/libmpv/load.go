// Package libmpv binds the libmpv client API and its software render API at
// run time through purego. It needs no cgo; the library is opened with dlopen.
package libmpv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
)

// ErrUnavailable means libmpv could not be loaded or is not a usable version.
var ErrUnavailable = errors.New("libmpv unavailable")

// ErrNotFound means none of the candidate paths names an existing file. It
// is returned together with ErrUnavailable. Any other load error means a
// library was found but could not be bound, which callers (tests included)
// should not mistake for libmpv being absent.
var ErrNotFound = errors.New("libmpv not found")

const libName = "libmpv.2.dylib"

// bundledLibName is the name media_kit's prebuilt macOS packages
// (media-kit/libmpv-darwin-build) give the library.
const bundledLibName = "libmpv.dylib"

type libraryIdentity struct {
	path string
	file os.FileInfo
}

var loadedLibrary struct {
	sync.Mutex
	identity libraryIdentity
}

// Load binds one libmpv image for the process. Explicit paths are the only
// candidates when provided. After binding, an explicit request must name the
// same file. Unsuccessful attempts do not prevent later calls from retrying.
func Load(paths ...string) error {
	loadedLibrary.Lock()
	defer loadedLibrary.Unlock()

	if bound := loadedLibrary.identity; bound.file != nil {
		if len(paths) == 0 {
			return nil
		}
		for _, path := range paths {
			if file, err := os.Stat(path); err == nil && os.SameFile(bound.file, file) {
				return nil
			}
		}
		return fmt.Errorf("%w: already bound to %q, which does not match any requested path %q",
			ErrUnavailable, bound.path, paths)
	}

	if len(paths) == 0 {
		paths = defaultPaths()
	}
	bound, err := loadFrom(paths)
	if err == nil {
		loadedLibrary.identity = bound
	}
	return err
}

func defaultPaths() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		frameworks := filepath.Join(filepath.Dir(exe), "..", "Frameworks")
		out = append(out,
			filepath.Join(frameworks, libName),
			filepath.Join(frameworks, bundledLibName),
		)
	}
	return append(out,
		"/opt/homebrew/lib/"+libName,
		"/usr/local/lib/"+libName,
		"/opt/local/lib/"+libName,
	)
}

// loadFrom tries each path in order and binds the first library whose client
// API major version is 2.
func loadFrom(paths []string) (libraryIdentity, error) {
	var errs []error
	missing := 0
	for _, p := range paths {
		path, err := filepath.Abs(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		file, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				missing++
			}
			errs = append(errs, err)
			continue
		}
		lib, err := openLibrary(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := bind(lib, file); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			closeLibrary(lib)
			continue
		}
		return libraryIdentity{path: path, file: file}, nil
	}
	if missing == len(paths) {
		return libraryIdentity{}, fmt.Errorf("%w: %w: %w", ErrUnavailable, ErrNotFound, errors.Join(errs...))
	}
	return libraryIdentity{}, fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(errs...))
}

// bind publishes the function table only after checking the loaded image,
// version, and all required symbols.
func bind(lib uintptr, requested os.FileInfo) error {
	versionSymbol, err := lookupSymbol(lib, "mpv_client_api_version")
	if err != nil {
		return err
	}
	path, err := libraryPath(versionSymbol)
	if err != nil {
		return err
	}
	actual, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(requested, actual) {
		return fmt.Errorf("mpv_client_api_version resolved in a different library %q", path)
	}
	var version func() uint64
	purego.RegisterFunc(&version, versionSymbol)
	if major := version() >> 16; major != 2 {
		return fmt.Errorf("client API major %d, want 2", major)
	}

	functions := []struct {
		name   string
		target any
	}{
		{"mpv_error_string", &mpvErrorString},
		{"mpv_free", &mpvFree},
		{"mpv_create", &mpvCreate},
		{"mpv_initialize", &mpvInitialize},
		{"mpv_terminate_destroy", &mpvTerminateDestroy},
		{"mpv_set_option_string", &mpvSetOptionString},
		{"mpv_command", &mpvCommand},
		{"mpv_set_property_string", &mpvSetPropertyString},
		{"mpv_get_property_string", &mpvGetPropertyString},
		{"mpv_get_property", &mpvGetProperty},
		{"mpv_observe_property", &mpvObserveProperty},
		{"mpv_wait_event", &mpvWaitEvent},
		{"mpv_wakeup", &mpvWakeup},
		{"mpv_render_context_create", &mpvRenderContextCreate},
		{"mpv_render_context_set_update_callback", &mpvRenderSetUpdateCallback},
		{"mpv_render_context_update", &mpvRenderUpdate},
		{"mpv_render_context_render", &mpvRenderRender},
		{"mpv_render_context_free", &mpvRenderFree},
		{"mpv_free_node_contents", &mpvFreeNodeContents},
	}
	symbols := make([]uintptr, len(functions))
	for i, fn := range functions {
		sym, err := lookupSymbol(lib, fn.name)
		if err != nil {
			return fmt.Errorf("symbol %s: %w", fn.name, err)
		}
		symbolPath, err := libraryPath(sym)
		if err != nil {
			return fmt.Errorf("symbol %s: %w", fn.name, err)
		}
		if symbolPath != path {
			return fmt.Errorf("symbol %s resolved in a different image %q", fn.name, symbolPath)
		}
		symbols[i] = sym
	}
	for i, fn := range functions {
		purego.RegisterFunc(fn.target, symbols[i])
	}
	apiVersion = version
	return nil
}
