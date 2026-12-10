//go:build darwin

package cf

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestBundleFunctionPointer(t *testing.T) {
	id := StringCreateWithCString("com.apple.opengl", StringEncodingASCII)
	if id == 0 {
		t.Fatal("CFStringCreateWithCString returned 0")
	}
	defer Release(id)
	bundle := BundleGetBundleWithIdentifier(id)
	if bundle == 0 {
		t.Fatal("no com.apple.opengl bundle")
	}
	name := StringCreateWithCString("glFlush", StringEncodingASCII)
	defer Release(name)
	if BundleGetFunctionPointerForName(bundle, name) == 0 {
		t.Fatal("glFlush pointer is 0")
	}
}

func TestDictionaryAndRetain(t *testing.T) {
	key := StringCreateWithCString("k", StringEncodingASCII)
	defer Release(key)
	d := DictionaryCreate([]uintptr{key}, []uintptr{BooleanTrue()})
	if d == 0 {
		t.Fatal("DictionaryCreate returned 0")
	}
	if n := DictionaryGetCount(d); n != 1 {
		t.Fatalf("count = %d", n)
	}
	if v := DictionaryGetValue(d, key); v != BooleanTrue() {
		t.Fatalf("value = %#x", v)
	}
	before := GetRetainCount(d)
	if Retain(d) != d || GetRetainCount(d) != before+1 {
		t.Fatalf("retain count did not rise from %d", before)
	}
	Release(d)
	if GetRetainCount(d) != before {
		t.Fatal("release did not drop the count")
	}
	Release(d)
	if empty := DictionaryCreate(nil, nil); empty == 0 {
		t.Fatal("empty dictionary is 0")
	} else {
		Release(empty)
	}
	// kCFAllocatorDefault is NULL on Apple platforms, which CF treats as the default.
	_ = AllocatorDefault()
}

func TestStringCreateWithCStringPtr(t *testing.T) {
	name := []byte("glFlush\x00")
	s := StringCreateWithCStringPtr(AllocatorDefault(), uintptr(unsafe.Pointer(&name[0])), StringEncodingASCII)
	runtime.KeepAlive(name)
	if s == 0 {
		t.Fatal("CFStringCreateWithCString returned 0")
	}
	defer Release(s)
	id := StringCreateWithCString("com.apple.opengl", StringEncodingASCII)
	defer Release(id)
	if BundleGetFunctionPointerForName(BundleGetBundleWithIdentifier(id), s) == 0 {
		t.Fatal("glFlush pointer is 0")
	}
}
