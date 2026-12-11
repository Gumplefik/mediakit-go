//go:build mediakit_trace

package texture

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// workerTrace drops the records of other threads and the update callbacks,
// which mpv makes from its own threads and also from inside
// mpv_render_context_set_update_callback.
func workerTrace(records []string) []string {
	var out []string
	for _, r := range records {
		if strings.HasPrefix(r, "worker: ") && !strings.Contains(r, "mpv_update_callback") {
			out = append(out, r)
		}
	}
	return out
}

// The traces of initMPV, render, copyPixelBuffer and deinit are the call
// lists of R§2.1 and R§2.3.
func TestTextureHWTrace(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := dispatch.NewSerialQueue()
	defer main.Close()
	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	var tex *TextureHW
	trace.Start()
	testutil.OnWorker(w, func() { tex = NewTextureHW(int64(h), func() {}, main) })
	got := workerTrace(trace.Stop())
	// Skip createPixelFormat/createContext/createTextureCache.
	for len(got) > 0 && got[0] != "worker: CGLSetCurrentContext(ctx#1)" {
		got = got[1:]
	}
	want := []string{
		"worker: CGLSetCurrentContext(ctx#1)",
		"worker: mpv_render_context_create(mpv#1, API_TYPE{opengl}, OPENGL_INIT_PARAMS{fn#1,ptr#nil}, INVALID)",
		"worker: mpv_render_context_set_update_callback(rc#1, fn#2, cbctx#1)",
		"worker: glGetError()",
		"worker: CGLSetCurrentContext(ctx#nil)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("initMPV trace:\n got %q\nwant %q", got, want)
	}

	size := geom.Size{Width: 64, Height: 48}
	testutil.OnWorker(w, func() { tex.Resize(size) })

	trace.Start()
	testutil.OnWorker(w, func() { tex.Render(size) })
	pb := tex.CopyPixelBuffer()
	got = trace.Stop()
	cf.Release(pb)
	fb := "fb#1"
	want = []string{
		"worker: CGLSetCurrentContext(ctx#1)",
		"worker: glBindFramebuffer(0x8D40, " + fb + ")",
		"worker: mpv_render_context_render(rc#1, OPENGL_FBO{" + fb + ",64,48,0}, INVALID)",
		"worker: glFlush()",
		"worker: glBindFramebuffer(0x8D40, fb#nil)",
		"worker: glGetError()",
		"worker: CGLSetCurrentContext(ctx#nil)",
		"other: CFRetain(pb#1)",
	}
	if g := append(workerTrace(got), lastCFRetain(got)); !reflect.DeepEqual(g, want) {
		t.Errorf("render trace:\n got %q\nwant %q", got, want)
	}

	trace.Start()
	testutil.OnWorker(w, func() { tex.Close() })
	got = workerTrace(trace.Stop())
	// After the three TextureGLContext closes (R§2.3 step 3).
	for len(got) > 0 && !strings.Contains(got[0], "mpv_render_context_set_update_callback") {
		got = got[1:]
	}
	want = []string{
		"worker: mpv_render_context_set_update_callback(rc#1, fn#nil, cbctx#nil)",
		"worker: mpv_render_context_free(rc#1)",
		"worker: glGetError()",
		"worker: CGLSetCurrentContext(ctx#nil)",
		"worker: CVOpenGLTextureCacheFlush(cache#1, 0)",
		"worker: CGLReleasePixelFormat(pix#1)",
		"worker: CGLSetCurrentContext(ctx#nil)",
		"worker: CGLReleaseContext(ctx#1)",
		"worker: CFRelease(cache#1)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("close trace:\n got %q\nwant %q", got, want)
	}
	if _, ok := textureCallbacks.Load(tex.callbackID); ok {
		t.Error("callback id still registered after Close")
	}
	h.TerminateDestroy()
}

// lastCFRetain returns the last "other: CFRetain(" record of got, skipping
// records such as "other: mpv_update_callback()" that mpv may trace after it,
// or "" if there is none.
func lastCFRetain(got []string) string {
	for i := len(got) - 1; i >= 0; i-- {
		if strings.HasPrefix(got[i], "other: CFRetain(") {
			return got[i]
		}
	}
	return ""
}
