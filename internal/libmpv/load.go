// Package libmpv binds the libmpv client API and its software render API at
// run time through purego. It needs no cgo; it uses dlopen or LoadLibraryExW.
package libmpv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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

// Skipped is a candidate path that was tried and not used.
type Skipped struct {
	Path string
	Err  error
}

// LoadReport says which library Load bound and which candidates it tried
// and passed over first, in search order.
type LoadReport struct {
	Path    string
	Skipped []Skipped
}

var loadedLibrary struct {
	sync.Mutex
	identity libraryIdentity
	report   LoadReport
}

// Loaded returns the report of the binding. ok is false until Load succeeds.
func Loaded() (report LoadReport, ok bool) {
	loadedLibrary.Lock()
	defer loadedLibrary.Unlock()
	if loadedLibrary.identity.file == nil {
		return LoadReport{}, false
	}
	r := loadedLibrary.report
	r.Skipped = append([]Skipped(nil), r.Skipped...)
	return r, true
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
	bound, skipped, err := loadFrom(paths)
	if err == nil {
		loadedLibrary.identity = bound
		loadedLibrary.report = LoadReport{Path: bound.path, Skipped: skipped}
	}
	return err
}

func defaultPaths() []string {
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return nil
		}
		return []string{filepath.Join(filepath.Dir(exe), "libmpv-2.dll")}
	}
	var out []string
	if exe, err := os.Executable(); err == nil {
		frameworks := filepath.Join(filepath.Dir(exe), "..", "Frameworks")
		out = append(out,
			filepath.Join(frameworks, libName),
			filepath.Join(frameworks, bundledLibName),
		)
	}
	for _, dir := range []string{"/opt/homebrew/lib", "/usr/local/lib", "/opt/local/lib"} {
		out = append(out, filepath.Join(dir, libName), filepath.Join(dir, bundledLibName))
	}
	return out
}

// loadFrom tries each path in order and binds the first library whose client
// API major version is 2. It also returns the candidates passed over.
func loadFrom(paths []string) (libraryIdentity, []Skipped, error) {
	var skipped []Skipped
	var errs []error
	missing := 0
	skip := func(path string, err error) {
		skipped = append(skipped, Skipped{Path: path, Err: err})
		errs = append(errs, err)
	}
	for _, p := range paths {
		path, err := filepath.Abs(p)
		if err != nil {
			skip(p, err)
			continue
		}
		file, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				missing++
			}
			skip(path, err)
			continue
		}
		lib, err := openLibrary(path)
		if err != nil {
			skip(path, err)
			continue
		}
		if err := bind(lib, file); err != nil {
			skip(path, fmt.Errorf("%s: %w", path, err))
			closeLibrary(lib)
			continue
		}
		return libraryIdentity{path: path, file: file}, skipped, nil
	}
	if missing == len(paths) {
		return libraryIdentity{}, nil, fmt.Errorf("%w: %w: %w", ErrUnavailable, ErrNotFound, errors.Join(errs...))
	}
	return libraryIdentity{}, nil, fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(errs...))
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
		{"mpv_create_weak_client", &mpvCreateWeakClient},
		{"mpv_destroy", &mpvDestroy},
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
