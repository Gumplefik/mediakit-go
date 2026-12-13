//go:build !darwin && !windows

package videoout

import "github.com/Gumplefik/mediakit-go/video"

// Output renders an mpv player's video into native frames. It is
// implemented on macOS and Windows; elsewhere Open returns ErrUnsupported.
type Output struct{}

// Open returns ErrUnsupported on this platform.
func Open(h video.MPVHandle, opt Options) (*Output, error) { return nil, ErrUnsupported }

// CopyPixelBuffer returns 0 on this platform.
func (o *Output) CopyPixelBuffer() uintptr { return 0 }

// Path returns PathNone on this platform.
func (o *Output) Path() Path { return PathNone }

// Err returns ErrUnsupported on this platform.
func (o *Output) Err() error { return ErrUnsupported }

// Size returns 0 x 0 on this platform.
func (o *Output) Size() (w, h int) { return 0, 0 }

// Frames returns 0.
func (o *Output) Frames() uint64 { return 0 }

// SetSize does nothing on this platform.
func (o *Output) SetSize(w, h int) {}

// SetGPU returns ErrUnsupported on this platform.
func (o *Output) SetGPU(registryID uint64) error { return ErrUnsupported }

// Close does nothing on this platform.
func (o *Output) Close() error { return nil }
