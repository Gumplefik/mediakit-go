package video

import "github.com/Gumplefik/mediakit-go/internal/libmpv"

// MPVHandle is the native address of an mpv_handle owned by the host.
// port: expose the handle type to callers outside the Go internal package.
type MPVHandle = libmpv.Handle

// LoadLibMPV loads the bindings used by video. Call it before passing an
// initialized host-owned MPVHandle to this package. With no paths, it searches
// the app's Frameworks directory (libmpv.2.dylib, then libmpv.dylib as
// media_kit's prebuilt packages name it) and the standard macOS install
// locations.
// Explicit paths disable that search. If the host loads libmpv itself, pass
// the path to the same library. A process already bound to a different file
// returns an error.
//
// port: the Go host loads the binding explicitly because it owns the player.
func LoadLibMPV(paths ...string) error {
	return libmpv.Load(paths...)
}
