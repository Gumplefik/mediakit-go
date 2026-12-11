//go:build darwin

package cv

import (
	"runtime"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
)

func TestTextureCacheFromPixelBuffer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cgl.Load(); err != nil {
		t.Fatal(err)
	}
	attrs := []int32{
		cgl.PFAOpenGLProfile, cgl.OGLPVersion_3_2_Core, cgl.PFAAccelerated, cgl.PFADoubleBuffer,
		cgl.PFAColorSize, 64, cgl.PFAColorFloat, cgl.PFABackingStore,
		cgl.PFAAllowOfflineRenderers, cgl.PFASupportsAutomaticGraphicsSwitching, 0,
	}
	var pix, ctx uintptr
	var npix int32
	if code := cgl.ChoosePixelFormat(&attrs[0], &pix, &npix); code != 0 || pix == 0 {
		t.Fatalf("no pixel format: %d", code)
	}
	defer cgl.ReleasePixelFormat(pix)
	if code := cgl.CreateContext(pix, 0, &ctx); code != 0 || ctx == 0 {
		t.Fatalf("CreateContext: %d", code)
	}
	defer cgl.ReleaseContext(ctx)

	var cache uintptr
	if code := OpenGLTextureCacheCreate(cf.AllocatorDefault(), 0, ctx, pix, 0, &cache); code != 0 || cache == 0 {
		t.Fatalf("OpenGLTextureCacheCreate: %d", code)
	}
	defer cf.Release(cache)

	key := MetalCompatibilityKey()
	if key == 0 {
		t.Fatal("no Metal compatibility key")
	}
	dict := cf.DictionaryCreate([]uintptr{key}, []uintptr{cf.BooleanTrue()})
	defer cf.Release(dict)
	var pb uintptr
	if code := PixelBufferCreate(cf.AllocatorDefault(), 64, 48, 0x42475241, dict, &pb); code != 0 || pb == 0 {
		t.Fatalf("PixelBufferCreate: %d", code)
	}
	defer cf.Release(pb)
	if PixelBufferGetWidth(pb) != 64 || PixelBufferGetHeight(pb) != 48 || PixelBufferGetBytesPerRow(pb) < 64*4 {
		t.Fatal("unexpected pixel buffer geometry")
	}
	if code := PixelBufferLockBaseAddress(pb, 0); code != 0 {
		t.Fatalf("lock: %d", code)
	}
	if PixelBufferGetBaseAddress(pb) == nil {
		t.Fatal("no base address")
	}
	PixelBufferUnlockBaseAddress(pb, 0)

	var tex uintptr
	if code := OpenGLTextureCacheCreateTextureFromImage(cf.AllocatorDefault(), cache, pb, 0, &tex); code != 0 || tex == 0 {
		t.Fatalf("CreateTextureFromImage: %d", code)
	}
	defer cf.Release(tex)
	if OpenGLTextureGetName(tex) == 0 {
		t.Fatal("texture name is 0")
	}
	const textureRectangle = 0x84F5
	if target := OpenGLTextureGetTarget(tex); target != textureRectangle {
		t.Errorf("texture target = %#x, want GL_TEXTURE_RECTANGLE (%#x)", target, textureRectangle)
	}
	if PixelBufferGetIOSurface(pb) == 0 {
		t.Error("pixel buffer is not backed by an IOSurface")
	}
	OpenGLTextureCacheFlush(cache, 0)
}
