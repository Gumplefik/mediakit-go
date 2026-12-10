//go:build darwin

package cf

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// StringEncodingASCII is kCFStringEncodingASCII.
const StringEncodingASCII = 0x0600

var (
	cfRetain           func(o uintptr) uintptr
	cfRelease          func(o uintptr)
	cfGetRetainCount   func(o uintptr) int
	cfDictCreate       func(alloc uintptr, keys, values *uintptr, n int, kcb, vcb uintptr) uintptr
	cfDictGetCount     func(d uintptr) int
	cfDictGetValue     func(d, key uintptr) uintptr
	cfStringCreate     func(alloc uintptr, s string, enc uint32) uintptr
	cfStringCreatePtr  func(alloc, cStr uintptr, enc uint32) uintptr
	cfBundleGetBundle  func(id uintptr) uintptr
	cfBundleGetFuncPtr func(bundle, name uintptr) uintptr
	cfTrue             uintptr
	cfAllocatorDefault uintptr
	dictKeyCallBacks   uintptr
	dictValueCallBacks uintptr
	bindErr            error
	bindOnce           sync.Once
)

// Load binds CoreFoundation once and reports why it could not. The functions
// below call it themselves; until it succeeds they return zero values.
func Load() error {
	bindOnce.Do(doBind)
	return bindErr
}

func doBind() {
	defer func() {
		if r := recover(); r != nil {
			bindErr = fmt.Errorf("binding CoreFoundation: %v", r)
		}
	}()
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		bindErr = err
		return
	}
	purego.RegisterLibFunc(&cfRetain, lib, "CFRetain")
	purego.RegisterLibFunc(&cfRelease, lib, "CFRelease")
	purego.RegisterLibFunc(&cfGetRetainCount, lib, "CFGetRetainCount")
	purego.RegisterLibFunc(&cfDictCreate, lib, "CFDictionaryCreate")
	purego.RegisterLibFunc(&cfDictGetCount, lib, "CFDictionaryGetCount")
	purego.RegisterLibFunc(&cfDictGetValue, lib, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&cfStringCreate, lib, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&cfStringCreatePtr, lib, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&cfBundleGetBundle, lib, "CFBundleGetBundleWithIdentifier")
	purego.RegisterLibFunc(&cfBundleGetFuncPtr, lib, "CFBundleGetFunctionPointerForName")
	// Constants are exported as pointer-sized variables holding the object.
	value := func(name string) uintptr {
		p, err := purego.Dlsym(lib, name)
		if err != nil {
			panic(err)
		}
		return **(**uintptr)(unsafe.Pointer(&p))
	}
	addr := func(name string) uintptr {
		p, err := purego.Dlsym(lib, name)
		if err != nil {
			panic(err)
		}
		return p
	}
	cfTrue = value("kCFBooleanTrue")
	cfAllocatorDefault = value("kCFAllocatorDefault")
	dictKeyCallBacks = addr("kCFTypeDictionaryKeyCallBacks")
	dictValueCallBacks = addr("kCFTypeDictionaryValueCallBacks")
}

// BooleanTrue is kCFBooleanTrue.
func BooleanTrue() uintptr {
	if Load() != nil {
		return 0
	}
	return cfTrue
}

// AllocatorDefault is kCFAllocatorDefault.
func AllocatorDefault() uintptr {
	if Load() != nil {
		return 0
	}
	return cfAllocatorDefault
}

// Retain is CFRetain.
func Retain(o uintptr) uintptr {
	if Load() != nil {
		return 0
	}
	return cfRetain(o)
}

// Release is CFRelease.
func Release(o uintptr) {
	if Load() != nil {
		return
	}
	cfRelease(o)
}

// GetRetainCount is CFGetRetainCount.
func GetRetainCount(o uintptr) int {
	if Load() != nil {
		return 0
	}
	return cfGetRetainCount(o)
}

// DictionaryCreate is CFDictionaryCreate with kCFAllocatorDefault and the
// kCFTypeDictionary key and value callbacks. keys and values must have the
// same length.
func DictionaryCreate(keys, values []uintptr) uintptr {
	if Load() != nil || len(keys) != len(values) {
		return 0
	}
	var k, v *uintptr
	if len(keys) > 0 {
		k, v = &keys[0], &values[0]
	}
	return cfDictCreate(cfAllocatorDefault, k, v, len(keys), dictKeyCallBacks, dictValueCallBacks)
}

// DictionaryGetCount is CFDictionaryGetCount.
func DictionaryGetCount(d uintptr) int {
	if Load() != nil {
		return 0
	}
	return cfDictGetCount(d)
}

// DictionaryGetValue is CFDictionaryGetValue.
func DictionaryGetValue(d, key uintptr) uintptr {
	if Load() != nil {
		return 0
	}
	return cfDictGetValue(d, key)
}

// StringCreateWithCString is CFStringCreateWithCString with
// kCFAllocatorDefault. The caller owns the result.
func StringCreateWithCString(s string, enc uint32) uintptr {
	if Load() != nil {
		return 0
	}
	return cfStringCreate(cfAllocatorDefault, s, enc)
}

// StringCreateWithCStringPtr is CFStringCreateWithCString taking the
// allocator and a NUL-terminated C string, as from a C callback. The caller
// owns the result.
func StringCreateWithCStringPtr(alloc, cStr uintptr, enc uint32) uintptr {
	if Load() != nil {
		return 0
	}
	return cfStringCreatePtr(alloc, cStr, enc)
}

// BundleGetBundleWithIdentifier is CFBundleGetBundleWithIdentifier; id is a
// CFStringRef.
func BundleGetBundleWithIdentifier(id uintptr) uintptr {
	if Load() != nil {
		return 0
	}
	return cfBundleGetBundle(id)
}

// BundleGetFunctionPointerForName is CFBundleGetFunctionPointerForName; name
// is a CFStringRef.
func BundleGetFunctionPointerForName(bundle, name uintptr) uintptr {
	if Load() != nil {
		return 0
	}
	return cfBundleGetFuncPtr(bundle, name)
}
