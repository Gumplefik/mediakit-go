//go:build darwin

package cgl

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Bindings added for layer 2 (videoout): GL fences, renderer queries and
// virtual screens. They are bound separately from Load's set so layer 1's
// binding stays as it was.

// CGL pixel format and renderer properties (CGLTypes.h).
const (
	PFARendererID         = 70
	PFAVirtualScreenCount = 128

	RPRendererID     = 70
	RPAccelerated    = 73
	RPOnline         = 129
	RPRegistryIDLow  = 140
	RPRegistryIDHigh = 141

	CPCurrentRendererID = 309
	CPGPURestartStatus  = 317

	// RendererIDMatchingMask is kCGLRendererIDMatchingMask: the bits of a
	// renderer ID that identify the renderer.
	RendererIDMatchingMask = 0x00FE7F00
)

// OpenGL fence and string enums.
const (
	SYNC_GPU_COMMANDS_COMPLETE = 0x9117
	SYNC_FLUSH_COMMANDS_BIT    = 0x00000001
	ALREADY_SIGNALED           = 0x911A
	TIMEOUT_EXPIRED            = 0x911B
	CONDITION_SATISFIED        = 0x911C
	WAIT_FAILED                = 0x911D
	RENDERER                   = 0x1F01
)

var (
	syncOnce             sync.Once
	syncErr              error
	fFenceSync           func(cond, flags uint32) uintptr
	fClientWaitSync      func(sync uintptr, flags uint32, timeout uint64) uint32
	fDeleteSync          func(sync uintptr)
	fGetString           func(name uint32) uintptr
	fGetVirtualScreen    func(ctx uintptr, vs *int32) int32
	fSetVirtualScreen    func(ctx uintptr, vs int32) int32
	fDescribePixelFormat func(pix uintptr, n, attr int32, v *int32) int32
	fQueryRendererInfo   func(mask uint32, rend *uintptr, n *int32) int32
	fDescribeRenderer    func(rend uintptr, n, prop int32, v *int32) int32
	fDestroyRendererInfo func(rend uintptr) int32
	fGetParameter        func(ctx uintptr, p int32, v *int32) int32
)

// LoadSync binds the functions of this file once; they return zero values
// until it succeeds.
func LoadSync() error {
	if err := Load(); err != nil {
		return err
	}
	syncOnce.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				syncErr = fmt.Errorf("binding OpenGL sync and renderer functions: %v", r)
			}
		}()
		lib, err := purego.Dlopen("/System/Library/Frameworks/OpenGL.framework/OpenGL",
			purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			syncErr = err
			return
		}
		purego.RegisterLibFunc(&fFenceSync, lib, "glFenceSync")
		purego.RegisterLibFunc(&fClientWaitSync, lib, "glClientWaitSync")
		purego.RegisterLibFunc(&fDeleteSync, lib, "glDeleteSync")
		purego.RegisterLibFunc(&fGetString, lib, "glGetString")
		purego.RegisterLibFunc(&fGetVirtualScreen, lib, "CGLGetVirtualScreen")
		purego.RegisterLibFunc(&fSetVirtualScreen, lib, "CGLSetVirtualScreen")
		purego.RegisterLibFunc(&fDescribePixelFormat, lib, "CGLDescribePixelFormat")
		purego.RegisterLibFunc(&fQueryRendererInfo, lib, "CGLQueryRendererInfo")
		purego.RegisterLibFunc(&fDescribeRenderer, lib, "CGLDescribeRenderer")
		purego.RegisterLibFunc(&fDestroyRendererInfo, lib, "CGLDestroyRendererInfo")
		purego.RegisterLibFunc(&fGetParameter, lib, "CGLGetParameter")
	})
	return syncErr
}

// FenceSync is glFenceSync.
func FenceSync(cond, flags uint32) uintptr {
	if LoadSync() != nil {
		return 0
	}
	return fFenceSync(cond, flags)
}

// ClientWaitSync is glClientWaitSync; timeout is in nanoseconds.
func ClientWaitSync(sync uintptr, flags uint32, timeout uint64) uint32 {
	if LoadSync() != nil {
		return WAIT_FAILED
	}
	return fClientWaitSync(sync, flags, timeout)
}

// DeleteSync is glDeleteSync.
func DeleteSync(sync uintptr) {
	if LoadSync() != nil {
		return
	}
	fDeleteSync(sync)
}

// GetString is glGetString, copied into a Go string ("" for NULL).
func GetString(name uint32) string {
	if LoadSync() != nil {
		return ""
	}
	return goString(fGetString(name))
}

// GetVirtualScreen is CGLGetVirtualScreen.
func GetVirtualScreen(ctx uintptr, vs *int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fGetVirtualScreen(ctx, vs)
}

// SetVirtualScreen is CGLSetVirtualScreen.
func SetVirtualScreen(ctx uintptr, vs int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fSetVirtualScreen(ctx, vs)
}

// DescribePixelFormat is CGLDescribePixelFormat.
func DescribePixelFormat(pix uintptr, n, attr int32, v *int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fDescribePixelFormat(pix, n, attr, v)
}

// QueryRendererInfo is CGLQueryRendererInfo.
func QueryRendererInfo(mask uint32, rend *uintptr, n *int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fQueryRendererInfo(mask, rend, n)
}

// DescribeRenderer is CGLDescribeRenderer.
func DescribeRenderer(rend uintptr, n, prop int32, v *int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fDescribeRenderer(rend, n, prop, v)
}

// DestroyRendererInfo is CGLDestroyRendererInfo.
func DestroyRendererInfo(rend uintptr) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fDestroyRendererInfo(rend)
}

// GetParameter is CGLGetParameter.
func GetParameter(ctx uintptr, p int32, v *int32) int32 {
	if LoadSync() != nil {
		return -1
	}
	return fGetParameter(ctx, p, v)
}

// goString copies a NUL-terminated C string.
func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	// Convert without tripping vet's unsafeptr check: p is a C address.
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
}
