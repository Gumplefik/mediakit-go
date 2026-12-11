package texture

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// glTestContext makes the pixel format, context and texture cache the way
// TextureHW.init does (R§2.1 steps 1-3) and tears them down like its deinit.
func glTestContext(t *testing.T) (ctx, cache uintptr) {
	t.Helper()
	pix, err := createPixelFormat()
	if err != nil {
		t.Fatal(err)
	}
	ctx, err = createContext(pix)
	if err != nil {
		deletePixelFormat(pix)
		t.Fatal(err)
	}
	cache, err = createTextureCache(ctx, pix)
	if err != nil {
		deletePixelFormat(pix)
		deleteContext(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		deleteTextureCache(cache)
		cf.Release(cache)
		deletePixelFormat(pix)
		deleteContext(ctx)
	})
	return ctx, cache
}

func requireNoCurrentContext(t *testing.T, after string) {
	t.Helper()
	if c := cgl.GetCurrentContext(); c != 0 {
		t.Fatalf("current context after %s = %#x, want nil", after, c)
	}
}

func TestPixelFormatAttributes(t *testing.T) {
	// R§2.1 step 1, element for element.
	want := []int32{99, 0x3200, 73, 5, 8, 64, 58, 76, 96, 101, 0}
	if got := pixelFormatAttributes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("attributes = %v, want %v", got, want)
	}
}

func TestTextureGLContext(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cache := glTestContext(t)
	size := geom.Size{Width: 64, Height: 48}

	// Each helper on its own leaves no current context.
	pb := createPixelBuffer(size)
	tex := createTexture(cache, pb)
	rb := createRenderBuffer(ctx, size)
	requireNoCurrentContext(t, "createRenderBuffer")
	fb := createFrameBuffer(ctx, rb, tex, size)
	requireNoCurrentContext(t, "createFrameBuffer")
	deleteTexture(ctx, tex)
	requireNoCurrentContext(t, "deleteTexture")
	deleteRenderBuffer(ctx, rb)
	requireNoCurrentContext(t, "deleteRenderBuffer")
	deleteFrameBuffer(ctx, fb)
	requireNoCurrentContext(t, "deleteFrameBuffer")
	cf.Release(tex)
	cf.Release(pb)

	c := newTextureGLContext(ctx, cache, size)
	requireNoCurrentContext(t, "newTextureGLContext")
	if c.texture == 0 || c.renderBuffer == 0 || c.frameBuffer == 0 || c.pixelBuffer == 0 {
		t.Fatalf("zero member: %+v", c)
	}
	cgl.SetCurrentContext(ctx)
	cgl.BindFramebuffer(cgl.FRAMEBUFFER, c.frameBuffer)
	status := cgl.CheckFramebufferStatus(cgl.FRAMEBUFFER)
	cgl.BindFramebuffer(cgl.FRAMEBUFFER, 0)
	cgl.SetCurrentContext(0)
	if status != 0x8CD5 {
		t.Fatalf("framebuffer status = %#x, want 0x8CD5", status)
	}
	c.close()
	requireNoCurrentContext(t, "close")
}

func TestTextureGLContextCloseReleases(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cache := glTestContext(t)

	c := newTextureGLContext(ctx, cache, geom.Size{Width: 64, Height: 48})
	pb, tex := c.pixelBuffer, c.texture
	cf.Retain(pb)
	cf.Retain(tex)
	texBefore := cf.GetRetainCount(tex)
	c.close()
	if n := cf.GetRetainCount(pb); n != 1 {
		t.Fatalf("pixel buffer retain count after close = %d, want 1", n)
	}
	if n := cf.GetRetainCount(tex); n != texBefore-1 {
		t.Fatalf("texture retain count after close = %d, want %d", n, texBefore-1)
	}
	cf.Release(tex)
	cf.Release(pb)
}

// A TextureGLContext deinitializes only when its last strong reference goes.
func TestTextureGLContextARC(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cache := glTestContext(t)
	c := newTextureGLContext(ctx, cache, geom.Size{Width: 64, Height: 48})
	pb := cf.Retain(c.pixelBuffer)
	defer cf.Release(pb)
	base := cf.GetRetainCount(pb)

	c.retain()  // e.g. copyPixelBuffer's local
	c.release() // the owner drops it
	if n := cf.GetRetainCount(pb); n != base {
		t.Fatalf("pixel buffer retain count = %d, want %d (deinit ran early)", n, base)
	}
	c.release()
	if n := cf.GetRetainCount(pb); n != base-1 {
		t.Fatalf("pixel buffer retain count = %d, want %d (deinit did not run)", n, base-1)
	}
}
