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

const libName = "libmpv.2.dylib"

var (
	loadOnce sync.Once
	loadErr  error
)

// Load opens libmpv once. It tries paths first, then the Frameworks directory
// next to the executable, then the Homebrew and MacPorts install locations.
// The result of the first call is returned by every later call.
func Load(paths ...string) error {
	loadOnce.Do(func() {
		candidates := append([]string{}, paths...)
		candidates = append(candidates, defaultPaths()...)
		loadErr = loadFrom(candidates)
	})
	return loadErr
}

func defaultPaths() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), "..", "Frameworks", libName))
	}
	return append(out,
		"/opt/homebrew/lib/"+libName,
		"/usr/local/lib/"+libName,
		"/opt/local/lib/"+libName,
	)
}

// loadFrom tries each path in order and binds the first library whose client
// API major version is 2.
func loadFrom(paths []string) error {
	var errs []error
	for _, p := range paths {
		lib, err := openLibrary(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		major, err := bind(lib)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			continue
		}
		if major != 2 {
			errs = append(errs, fmt.Errorf("%s: client API major %d, want 2", p, major))
			continue
		}
		return nil
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(errs...))
}

// bind registers every libmpv function used by this package. A missing
// symbol surfaces as an error instead of a panic.
func bind(lib uintptr) (major uint64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("binding symbols: %v", r)
		}
	}()
	purego.RegisterLibFunc(&apiVersion, lib, "mpv_client_api_version")
	purego.RegisterLibFunc(&mpvErrorString, lib, "mpv_error_string")
	purego.RegisterLibFunc(&mpvFree, lib, "mpv_free")
	purego.RegisterLibFunc(&mpvCreate, lib, "mpv_create")
	purego.RegisterLibFunc(&mpvInitialize, lib, "mpv_initialize")
	purego.RegisterLibFunc(&mpvTerminateDestroy, lib, "mpv_terminate_destroy")
	purego.RegisterLibFunc(&mpvSetOptionString, lib, "mpv_set_option_string")
	purego.RegisterLibFunc(&mpvCommand, lib, "mpv_command")
	purego.RegisterLibFunc(&mpvSetPropertyString, lib, "mpv_set_property_string")
	purego.RegisterLibFunc(&mpvGetPropertyString, lib, "mpv_get_property_string")
	purego.RegisterLibFunc(&mpvGetProperty, lib, "mpv_get_property")
	purego.RegisterLibFunc(&mpvObserveProperty, lib, "mpv_observe_property")
	purego.RegisterLibFunc(&mpvWaitEvent, lib, "mpv_wait_event")
	purego.RegisterLibFunc(&mpvWakeup, lib, "mpv_wakeup")
	purego.RegisterLibFunc(&mpvRenderContextCreate, lib, "mpv_render_context_create")
	purego.RegisterLibFunc(&mpvRenderSetUpdateCallback, lib, "mpv_render_context_set_update_callback")
	purego.RegisterLibFunc(&mpvRenderUpdate, lib, "mpv_render_context_update")
	purego.RegisterLibFunc(&mpvRenderRender, lib, "mpv_render_context_render")
	purego.RegisterLibFunc(&mpvRenderFree, lib, "mpv_render_context_free")
	bindRaw(lib)
	return apiVersion() >> 16, nil
}
