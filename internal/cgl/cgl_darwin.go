//go:build darwin

package cgl

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// CGL pixel format attributes (CGLTypes.h).
const (
	PFADoubleBuffer                       = 5
	PFAColorSize                          = 8
	PFAAccelerated                        = 73
	PFABackingStore                       = 76
	PFAColorFloat                         = 58
	PFAAllowOfflineRenderers              = 96
	PFAOpenGLProfile                      = 99
	PFASupportsAutomaticGraphicsSwitching = 101
	OGLPVersion_3_2_Core                  = 0x3200
)

// OpenGL enums.
const (
	RENDERBUFFER       = 0x8D41
	DEPTH24_STENCIL8   = 0x88F0
	TEXTURE_RECTANGLE  = 0x84F5
	TEXTURE_MAG_FILTER = 0x2800
	TEXTURE_MIN_FILTER = 0x2801
	LINEAR             = 0x2601
	FRAMEBUFFER        = 0x8D40
	COLOR_ATTACHMENT0  = 0x8CE0
	DEPTH_ATTACHMENT   = 0x8D00
	// Used by tests.
	FRAMEBUFFER_COMPLETE = 0x8CD5
	BGRA                 = 0x80E1
	UNSIGNED_BYTE        = 0x1401
)

var (
	bindOnce                 sync.Once
	bindErr                  error
	fChoosePixelFormat       func(attrs *int32, pix *uintptr, npix *int32) int32
	fCreateContext           func(pix, share uintptr, ctx *uintptr) int32
	fErrorString             func(err int32) string
	fSetCurrentContext       func(ctx uintptr) int32
	fGetCurrentContext       func() uintptr
	fReleasePixelFormat      func(pix uintptr)
	fReleaseContext          func(ctx uintptr)
	fGenRenderbuffers        func(n int32, out *uint32)
	fGenFramebuffers         func(n int32, out *uint32)
	fDeleteRenderbuffers     func(n int32, names *uint32)
	fDeleteFramebuffers      func(n int32, names *uint32)
	fDeleteTextures          func(n int32, names *uint32)
	fBindRenderbuffer        func(target, name uint32)
	fBindFramebuffer         func(target, name uint32)
	fBindTexture             func(target, name uint32)
	fRenderbufferStorage     func(target, format uint32, w, h int32)
	fTexParameteri           func(target, pname uint32, v int32)
	fViewport                func(x, y, w, h int32)
	fFramebufferTexture2D    func(target, attach, textarget, tex uint32, level int32)
	fFramebufferRenderbuffer func(target, attach, rbtarget, rb uint32)
	fGetError                func() uint32
	fFlush                   func()
	fReadPixels              func(x, y, w, h int32, format, typ uint32, pixels unsafe.Pointer)
	fCheckFramebufferStatus  func(target uint32) uint32
)

// Load binds OpenGL.framework once and reports why it could not. The
// functions below call it themselves; until it succeeds they return zero
// values and do nothing.
func Load() error {
	bindOnce.Do(doBind)
	return bindErr
}

func doBind() {
	defer func() {
		if r := recover(); r != nil {
			bindErr = fmt.Errorf("binding OpenGL: %v", r)
		}
	}()
	lib, err := purego.Dlopen("/System/Library/Frameworks/OpenGL.framework/OpenGL",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		bindErr = err
		return
	}
	purego.RegisterLibFunc(&fChoosePixelFormat, lib, "CGLChoosePixelFormat")
	purego.RegisterLibFunc(&fCreateContext, lib, "CGLCreateContext")
	purego.RegisterLibFunc(&fErrorString, lib, "CGLErrorString")
	purego.RegisterLibFunc(&fSetCurrentContext, lib, "CGLSetCurrentContext")
	purego.RegisterLibFunc(&fGetCurrentContext, lib, "CGLGetCurrentContext")
	purego.RegisterLibFunc(&fReleasePixelFormat, lib, "CGLReleasePixelFormat")
	purego.RegisterLibFunc(&fReleaseContext, lib, "CGLReleaseContext")
	purego.RegisterLibFunc(&fGenRenderbuffers, lib, "glGenRenderbuffers")
	purego.RegisterLibFunc(&fGenFramebuffers, lib, "glGenFramebuffers")
	purego.RegisterLibFunc(&fDeleteRenderbuffers, lib, "glDeleteRenderbuffers")
	purego.RegisterLibFunc(&fDeleteFramebuffers, lib, "glDeleteFramebuffers")
	purego.RegisterLibFunc(&fDeleteTextures, lib, "glDeleteTextures")
	purego.RegisterLibFunc(&fBindRenderbuffer, lib, "glBindRenderbuffer")
	purego.RegisterLibFunc(&fBindFramebuffer, lib, "glBindFramebuffer")
	purego.RegisterLibFunc(&fBindTexture, lib, "glBindTexture")
	purego.RegisterLibFunc(&fRenderbufferStorage, lib, "glRenderbufferStorage")
	purego.RegisterLibFunc(&fTexParameteri, lib, "glTexParameteri")
	purego.RegisterLibFunc(&fViewport, lib, "glViewport")
	purego.RegisterLibFunc(&fFramebufferTexture2D, lib, "glFramebufferTexture2D")
	purego.RegisterLibFunc(&fFramebufferRenderbuffer, lib, "glFramebufferRenderbuffer")
	purego.RegisterLibFunc(&fGetError, lib, "glGetError")
	purego.RegisterLibFunc(&fFlush, lib, "glFlush")
	purego.RegisterLibFunc(&fReadPixels, lib, "glReadPixels")
	purego.RegisterLibFunc(&fCheckFramebufferStatus, lib, "glCheckFramebufferStatus")
}

// ChoosePixelFormat is CGLChoosePixelFormat.
func ChoosePixelFormat(attrs *int32, pix *uintptr, npix *int32) int32 {
	if Load() != nil {
		return 0
	}
	return fChoosePixelFormat(attrs, pix, npix)
}

// CreateContext is CGLCreateContext.
func CreateContext(pix, share uintptr, ctx *uintptr) int32 {
	if Load() != nil {
		return 0
	}
	return fCreateContext(pix, share, ctx)
}

// ErrorString is CGLErrorString.
func ErrorString(err int32) string {
	if Load() != nil {
		return ""
	}
	return fErrorString(err)
}

// SetCurrentContext is CGLSetCurrentContext.
func SetCurrentContext(ctx uintptr) int32 {
	if Load() != nil {
		return 0
	}
	return fSetCurrentContext(ctx)
}

// GetCurrentContext is CGLGetCurrentContext.
func GetCurrentContext() uintptr {
	if Load() != nil {
		return 0
	}
	return fGetCurrentContext()
}

// ReleasePixelFormat is CGLReleasePixelFormat.
func ReleasePixelFormat(pix uintptr) {
	if Load() != nil {
		return
	}
	fReleasePixelFormat(pix)
}

// ReleaseContext is CGLReleaseContext.
func ReleaseContext(ctx uintptr) {
	if Load() != nil {
		return
	}
	fReleaseContext(ctx)
}

// GenRenderbuffers is glGenRenderbuffers.
func GenRenderbuffers(n int32, out *uint32) {
	if Load() != nil {
		return
	}
	fGenRenderbuffers(n, out)
}

// GenFramebuffers is glGenFramebuffers.
func GenFramebuffers(n int32, out *uint32) {
	if Load() != nil {
		return
	}
	fGenFramebuffers(n, out)
}

// DeleteRenderbuffers is glDeleteRenderbuffers.
func DeleteRenderbuffers(n int32, names *uint32) {
	if Load() != nil {
		return
	}
	fDeleteRenderbuffers(n, names)
}

// DeleteFramebuffers is glDeleteFramebuffers.
func DeleteFramebuffers(n int32, names *uint32) {
	if Load() != nil {
		return
	}
	fDeleteFramebuffers(n, names)
}

// DeleteTextures is glDeleteTextures.
func DeleteTextures(n int32, names *uint32) {
	if Load() != nil {
		return
	}
	fDeleteTextures(n, names)
}

// BindRenderbuffer is glBindRenderbuffer.
func BindRenderbuffer(target, name uint32) {
	if Load() != nil {
		return
	}
	fBindRenderbuffer(target, name)
}

// BindFramebuffer is glBindFramebuffer.
func BindFramebuffer(target, name uint32) {
	if Load() != nil {
		return
	}
	fBindFramebuffer(target, name)
}

// BindTexture is glBindTexture.
func BindTexture(target, name uint32) {
	if Load() != nil {
		return
	}
	fBindTexture(target, name)
}

// RenderbufferStorage is glRenderbufferStorage.
func RenderbufferStorage(target, format uint32, w, h int32) {
	if Load() != nil {
		return
	}
	fRenderbufferStorage(target, format, w, h)
}

// TexParameteri is glTexParameteri.
func TexParameteri(target, pname uint32, v int32) {
	if Load() != nil {
		return
	}
	fTexParameteri(target, pname, v)
}

// Viewport is glViewport.
func Viewport(x, y, w, h int32) {
	if Load() != nil {
		return
	}
	fViewport(x, y, w, h)
}

// FramebufferTexture2D is glFramebufferTexture2D.
func FramebufferTexture2D(target, attach, textarget, tex uint32, level int32) {
	if Load() != nil {
		return
	}
	fFramebufferTexture2D(target, attach, textarget, tex, level)
}

// FramebufferRenderbuffer is glFramebufferRenderbuffer.
func FramebufferRenderbuffer(target, attach, rbtarget, rb uint32) {
	if Load() != nil {
		return
	}
	fFramebufferRenderbuffer(target, attach, rbtarget, rb)
}

// GetError is glGetError.
func GetError() uint32 {
	if Load() != nil {
		return 0
	}
	return fGetError()
}

// Flush is glFlush.
func Flush() {
	if Load() != nil {
		return
	}
	fFlush()
}

// ReadPixels is glReadPixels.
func ReadPixels(x, y, w, h int32, format, typ uint32, pixels unsafe.Pointer) {
	if Load() != nil {
		return
	}
	fReadPixels(x, y, w, h, format, typ, pixels)
}

// CheckFramebufferStatus is glCheckFramebufferStatus.
func CheckFramebufferStatus(target uint32) uint32 {
	if Load() != nil {
		return 0
	}
	return fCheckFramebufferStatus(target)
}
