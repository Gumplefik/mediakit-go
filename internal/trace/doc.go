// Package trace records the native calls the video package makes, so tests
// can compare them with the call sequences of media_kit's Swift code. It
// records only when built with the mediakit_trace tag; otherwise Call,
// SetThreadRole and ClearThreadRole do nothing.
package trace
