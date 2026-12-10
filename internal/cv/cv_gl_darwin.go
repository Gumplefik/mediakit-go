//go:build darwin

package cv

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Raw CoreVideo bindings for media_kit's OpenGL helpers. They work on plain
// uintptr references; the Pool/Buffer API in cv_darwin.go is separate.

var (
	pbCreate         func(alloc, w, h uintptr, format uint32, attrs uintptr, out *uintptr) int32
	glCacheCreate    func(alloc, cacheAttrs, cglCtx, cglPix, texAttrs uintptr, out *uintptr) int32
	glCacheCreateTex func(alloc, cache, image, attrs uintptr, out *uintptr) int32
	glCacheFlush     func(cache uintptr, flags uint64)
	glTexGetName     func(tex uintptr) uint32
	glTexGetTarget   func(tex uintptr) uint32
	pbGetIOSurface   func(buf uintptr) uintptr

	glBindOnce sync.Once
	glBindErr  error
)

// bindGL binds the functions below on top of bind().
func bindGL() error {
	if err := bind(); err != nil {
		return err
	}
	glBindOnce.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				glBindErr = fmt.Errorf("binding CoreVideo OpenGL: %v", r)
			}
		}()
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo",
			purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			glBindErr = err
			return
		}
		purego.RegisterLibFunc(&pbCreate, lib, "CVPixelBufferCreate")
		purego.RegisterLibFunc(&glCacheCreate, lib, "CVOpenGLTextureCacheCreate")
		purego.RegisterLibFunc(&glCacheCreateTex, lib, "CVOpenGLTextureCacheCreateTextureFromImage")
		purego.RegisterLibFunc(&glCacheFlush, lib, "CVOpenGLTextureCacheFlush")
		purego.RegisterLibFunc(&glTexGetName, lib, "CVOpenGLTextureGetName")
		purego.RegisterLibFunc(&glTexGetTarget, lib, "CVOpenGLTextureGetTarget")
		purego.RegisterLibFunc(&pbGetIOSurface, lib, "CVPixelBufferGetIOSurface")
	})
	return glBindErr
}

// Load binds the raw functions of this file; they return zero values until
// it succeeds.
func Load() error { return bindGL() }

// PixelFormatType32BGRA is kCVPixelFormatType_32BGRA.
const PixelFormatType32BGRA = pixelFormat32BGRA

// MetalCompatibilityKey is kCVPixelBufferMetalCompatibilityKey.
func MetalCompatibilityKey() uintptr {
	if bind() != nil {
		return 0
	}
	return keyMetal
}

// PixelBufferCreate is CVPixelBufferCreate; the caller owns *out.
func PixelBufferCreate(alloc, w, h uintptr, format uint32, attrs uintptr, out *uintptr) int32 {
	if bindGL() != nil {
		return -1
	}
	return pbCreate(alloc, w, h, format, attrs, out)
}

// OpenGLTextureCacheCreate is CVOpenGLTextureCacheCreate; the caller owns *out.
func OpenGLTextureCacheCreate(alloc, cacheAttrs, cglCtx, cglPix, texAttrs uintptr, out *uintptr) int32 {
	if bindGL() != nil {
		return -1
	}
	return glCacheCreate(alloc, cacheAttrs, cglCtx, cglPix, texAttrs, out)
}

// OpenGLTextureCacheCreateTextureFromImage is
// CVOpenGLTextureCacheCreateTextureFromImage; the caller owns *out.
func OpenGLTextureCacheCreateTextureFromImage(alloc, cache, image, attrs uintptr, out *uintptr) int32 {
	if bindGL() != nil {
		return -1
	}
	return glCacheCreateTex(alloc, cache, image, attrs, out)
}

// OpenGLTextureCacheFlush is CVOpenGLTextureCacheFlush.
func OpenGLTextureCacheFlush(cache uintptr, flags uint64) {
	if bindGL() != nil {
		return
	}
	glCacheFlush(cache, flags)
}

// OpenGLTextureGetName is CVOpenGLTextureGetName.
func OpenGLTextureGetName(tex uintptr) uint32 {
	if bindGL() != nil {
		return 0
	}
	return glTexGetName(tex)
}

// OpenGLTextureGetTarget is CVOpenGLTextureGetTarget.
func OpenGLTextureGetTarget(tex uintptr) uint32 {
	if bindGL() != nil {
		return 0
	}
	return glTexGetTarget(tex)
}

// PixelBufferGetIOSurface is CVPixelBufferGetIOSurface.
func PixelBufferGetIOSurface(buf uintptr) uintptr {
	if bindGL() != nil {
		return 0
	}
	return pbGetIOSurface(buf)
}

// PixelBufferLockBaseAddress is CVPixelBufferLockBaseAddress.
func PixelBufferLockBaseAddress(buf uintptr, flags uint64) int32 {
	if bind() != nil {
		return -1
	}
	return bufLock(buf, flags)
}

// PixelBufferUnlockBaseAddress is CVPixelBufferUnlockBaseAddress.
func PixelBufferUnlockBaseAddress(buf uintptr, flags uint64) int32 {
	if bind() != nil {
		return -1
	}
	return bufUnlock(buf, flags)
}

// PixelBufferGetBaseAddress is CVPixelBufferGetBaseAddress.
func PixelBufferGetBaseAddress(buf uintptr) unsafe.Pointer {
	if bind() != nil {
		return nil
	}
	return bufBase(buf)
}

// PixelBufferGetBytesPerRow is CVPixelBufferGetBytesPerRow.
func PixelBufferGetBytesPerRow(buf uintptr) uint {
	if bind() != nil {
		return 0
	}
	return bufStride(buf)
}

// PixelBufferGetWidth is CVPixelBufferGetWidth.
func PixelBufferGetWidth(buf uintptr) uint {
	if bind() != nil {
		return 0
	}
	return bufWidth(buf)
}

// PixelBufferGetHeight is CVPixelBufferGetHeight.
func PixelBufferGetHeight(buf uintptr) uint {
	if bind() != nil {
		return 0
	}
	return bufHeight(buf)
}
