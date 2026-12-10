// Package cv binds the CoreVideo pieces needed to hand mpv's software
// renderer an IOSurface-backed BGRA pixel buffer that Metal can sample.
package cv

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// SWFormat is the mpv software-render pixel format laid out as a
// kCVPixelFormatType_32BGRA buffer, with the alpha byte left to Opaque.
// Asked for "bgra" itself, mpv premultiplies and unpremultiplies every pixel
// of an opaque video: that costs it more than the rest of the conversion.
const SWFormat = "bgr0"

// Opaque sets the alpha byte of each pixel mpv rendered in SWFormat to 255,
// which mpv leaves 0.
func Opaque(ptr unsafe.Pointer, w, h, stride int) {
	for y := 0; y < h; y++ {
		row := unsafe.Slice((*uint32)(unsafe.Add(ptr, y*stride)), w)
		for x := range row {
			row[x] |= 0xff000000
		}
	}
}

const (
	pixelFormat32BGRA = 0x42475241 // 'BGRA'
	numberSInt32Type  = 3          // kCFNumberSInt32Type
)

var (
	poolCreate   func(alloc, poolAttrs, bufAttrs uintptr, out *uintptr) int32
	poolRelease  func(pool uintptr)
	poolGet      func(alloc, pool uintptr, out *uintptr) int32
	bufLock      func(buf uintptr, flags uint64) int32
	bufUnlock    func(buf uintptr, flags uint64) int32
	bufBase      func(buf uintptr) unsafe.Pointer
	bufStride    func(buf uintptr) uint
	bufWidth     func(buf uintptr) uint
	bufHeight    func(buf uintptr) uint
	cfRetain     func(o uintptr) uintptr
	cfRelease    func(o uintptr)
	cfDictCreate func(alloc uintptr, keys, values *uintptr, n int, kcb, vcb uintptr) uintptr
	cfNumCreate  func(alloc uintptr, typ int, v *int32) uintptr
	bound        bool
	bindErr      error
	keyPixelFmt  uintptr
	keyWidth     uintptr
	keyHeight    uintptr
	keyIOSurface uintptr
	keyMetal     uintptr
	cfTrue       uintptr
	dictKeyCB    uintptr
	dictValueCB  uintptr
)

var bindOnce sync.Once

func bind() error {
	bindOnce.Do(doBind)
	return bindErr
}

func doBind() {
	defer func() {
		if r := recover(); r != nil {
			bindErr = fmt.Errorf("binding CoreVideo: %v", r)
		}
	}()
	flags := purego.RTLD_GLOBAL | purego.RTLD_NOW
	cv, err := purego.Dlopen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo", flags)
	if err != nil {
		bindErr = err
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", flags)
	if err != nil {
		bindErr = err
		return
	}
	purego.RegisterLibFunc(&poolCreate, cv, "CVPixelBufferPoolCreate")
	purego.RegisterLibFunc(&poolRelease, cv, "CVPixelBufferPoolRelease")
	purego.RegisterLibFunc(&poolGet, cv, "CVPixelBufferPoolCreatePixelBuffer")
	purego.RegisterLibFunc(&bufLock, cv, "CVPixelBufferLockBaseAddress")
	purego.RegisterLibFunc(&bufUnlock, cv, "CVPixelBufferUnlockBaseAddress")
	purego.RegisterLibFunc(&bufBase, cv, "CVPixelBufferGetBaseAddress")
	purego.RegisterLibFunc(&bufStride, cv, "CVPixelBufferGetBytesPerRow")
	purego.RegisterLibFunc(&bufWidth, cv, "CVPixelBufferGetWidth")
	purego.RegisterLibFunc(&bufHeight, cv, "CVPixelBufferGetHeight")
	purego.RegisterLibFunc(&cfRetain, cf, "CFRetain")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&cfDictCreate, cf, "CFDictionaryCreate")
	purego.RegisterLibFunc(&cfNumCreate, cf, "CFNumberCreate")
	// Constants are exported as pointer-sized variables holding the object.
	value := func(lib uintptr, name string) uintptr {
		p, err := purego.Dlsym(lib, name)
		if err != nil {
			panic(err)
		}
		return **(**uintptr)(unsafe.Pointer(&p))
	}
	addr := func(lib uintptr, name string) uintptr {
		p, err := purego.Dlsym(lib, name)
		if err != nil {
			panic(err)
		}
		return p
	}
	keyPixelFmt = value(cv, "kCVPixelBufferPixelFormatTypeKey")
	keyWidth = value(cv, "kCVPixelBufferWidthKey")
	keyHeight = value(cv, "kCVPixelBufferHeightKey")
	keyIOSurface = value(cv, "kCVPixelBufferIOSurfacePropertiesKey")
	keyMetal = value(cv, "kCVPixelBufferMetalCompatibilityKey")
	cfTrue = value(cf, "kCFBooleanTrue")
	dictKeyCB = addr(cf, "kCFTypeDictionaryKeyCallBacks")
	dictValueCB = addr(cf, "kCFTypeDictionaryValueCallBacks")
}

// Pool hands out w*h BGRA pixel buffers backed by IOSurfaces and compatible
// with Metal.
type Pool struct {
	pool uintptr
	w, h int
}

// NewPool creates a pool of w*h buffers.
func NewPool(w, h int) (*Pool, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("cv: invalid size %dx%d", w, h)
	}
	if err := bind(); err != nil {
		return nil, err
	}
	num := func(v int) uintptr {
		n := int32(v)
		return cfNumCreate(0, numberSInt32Type, &n)
	}
	nw, nh, nf := num(w), num(h), num(pixelFormat32BGRA)
	empty := cfDictCreate(0, nil, nil, 0, dictKeyCB, dictValueCB)
	keys := []uintptr{keyWidth, keyHeight, keyPixelFmt, keyIOSurface, keyMetal}
	values := []uintptr{nw, nh, nf, empty, cfTrue}
	attrs := cfDictCreate(0, &keys[0], &values[0], len(keys), dictKeyCB, dictValueCB)
	defer func() {
		for _, o := range []uintptr{nw, nh, nf, empty, attrs} {
			cfRelease(o)
		}
	}()
	var pool uintptr
	if code := poolCreate(0, 0, attrs, &pool); code != 0 || pool == 0 {
		return nil, fmt.Errorf("cv: CVPixelBufferPoolCreate failed (%d)", code)
	}
	return &Pool{pool: pool, w: w, h: h}, nil
}

// Get returns a buffer with a reference the caller owns; Release it.
func (p *Pool) Get() (Buffer, error) {
	if p.pool == 0 {
		return 0, errors.New("cv: pool released")
	}
	var buf uintptr
	if code := poolGet(0, p.pool, &buf); code != 0 || buf == 0 {
		return 0, fmt.Errorf("cv: CVPixelBufferPoolCreatePixelBuffer failed (%d)", code)
	}
	return Buffer(buf), nil
}

// Release frees the pool. Buffers already handed out stay valid.
func (p *Pool) Release() {
	if p.pool != 0 {
		poolRelease(p.pool)
		p.pool = 0
	}
}

// Buffer is a CVPixelBufferRef.
type Buffer uintptr

// Lock maps the buffer for CPU access and returns its base address and row
// stride in bytes. Pair a Lock that succeeds with Unlock.
func (b Buffer) Lock() (ptr unsafe.Pointer, stride int, err error) {
	if code := bufLock(uintptr(b), 0); code != 0 {
		return nil, 0, fmt.Errorf("cv: CVPixelBufferLockBaseAddress failed (%d)", code)
	}
	if ptr = bufBase(uintptr(b)); ptr == nil {
		bufUnlock(uintptr(b), 0)
		return nil, 0, errors.New("cv: pixel buffer has no base address")
	}
	return ptr, int(bufStride(uintptr(b))), nil
}

// Unlock ends CPU access started by Lock.
func (b Buffer) Unlock() { bufUnlock(uintptr(b), 0) }

// Retain adds a reference.
func (b Buffer) Retain() { cfRetain(uintptr(b)) }

// Release drops a reference.
func (b Buffer) Release() { cfRelease(uintptr(b)) }

// Size returns the buffer's width and height in pixels.
func (b Buffer) Size() (w, h int) { return int(bufWidth(uintptr(b))), int(bufHeight(uintptr(b))) }
