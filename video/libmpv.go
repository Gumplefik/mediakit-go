package video

import "github.com/Gumplefik/mediakit-go/internal/libmpv"

// MPVHandle is the native address of an mpv_handle owned by the host.
// port: expose the handle type to callers outside the Go internal package.
type MPVHandle = libmpv.Handle

// LoadLibMPV loads the bindings used by video. Call it before passing an
// initialized host-owned MPVHandle to this package. With no paths on Windows, it looks for
// libmpv-2.dll beside the executable. On macOS it searches
// the app's Frameworks directory and then the Homebrew and MacPorts
// locations, each under libmpv.2.dylib and then libmpv.dylib (the name
// media_kit's prebuilt packages use). A candidate that is missing or fails
// to load is skipped; LoadedLibMPV reports which one was used.
// Explicit paths disable that search. If the host loads libmpv itself, pass
// the path to the same library. A process already bound to a different file
// returns an error.
//
// port: the Go host loads the binding explicitly because it owns the player.
func LoadLibMPV(paths ...string) error {
	return libmpv.Load(paths...)
}

// LibMPVSkipped is a candidate LoadLibMPV tried and did not use, with why.
type LibMPVSkipped = libmpv.Skipped

// LibMPVLoadReport says which file LoadLibMPV bound and which candidates it
// passed over first, in search order. A non-empty Skipped with a Path outside
// the app's Frameworks directory usually means the bundled copy failed to
// load (often a missing rpath) and a system install was used instead.
type LibMPVLoadReport = libmpv.LoadReport

// LoadedLibMPV returns the report of the bound library; ok is false until
// LoadLibMPV succeeds.
//
// port: no upstream counterpart; the Go host loads libmpv itself.
func LoadedLibMPV() (report LibMPVLoadReport, ok bool) {
	return libmpv.Loaded()
}
