//go:build mediakit_trace

package texture

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// The trace of createFrameBuffer is the call list of R§2.1 step 4, deferred
// calls included in reverse order of declaration.
func TestCreateFrameBufferTrace(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cache := glTestContext(t)
	size := geom.Size{Width: 64, Height: 48}
	pb := createPixelBuffer(size)
	tex := createTexture(cache, pb)
	rb := createRenderBuffer(ctx, size)

	trace.Start()
	fb := createFrameBuffer(ctx, rb, tex, size)
	got := trace.Stop()

	want := []string{
		"other: CGLSetCurrentContext(ctx#1)",
		"other: CVOpenGLTextureGetName(tex#1)",
		"other: glBindTexture(0x84F5, glname#1)",
		"other: glTexParameteri(0x84F5, 0x2800, 0x2601)",
		"other: glTexParameteri(0x84F5, 0x2801, 0x2601)",
		"other: glViewport(0, 0, 64, 48)",
		"other: glGenFramebuffers(1)",
		"other: glBindFramebuffer(0x8D40, fb#1)",
		"other: glFramebufferTexture2D(0x8D40, 0x8CE0, 0x84F5, glname#1, 0)",
		"other: glFramebufferRenderbuffer(0x8D40, 0x8D00, 0x8D41, rb#1)",
		"other: glBindFramebuffer(0x8D40, fb#nil)",
		"other: glBindTexture(0x84F5, glname#nil)",
		"other: glGetError()",
		"other: CGLSetCurrentContext(ctx#nil)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace:\n got %q\nwant %q", got, want)
	}

	deleteTexture(ctx, tex)
	deleteRenderBuffer(ctx, rb)
	deleteFrameBuffer(ctx, fb)
	cf.Release(tex)
	cf.Release(pb)
}
