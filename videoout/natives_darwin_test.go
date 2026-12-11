package videoout

import (
	"fmt"
	"sort"
	"sync"
	"testing"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// ledger wraps natives for tests: it counts every object created and
// released, so a test can assert nothing leaked, and makes chosen calls
// fail.
type ledger struct {
	mu    sync.Mutex
	live  map[string]int // "kind:address" -> references held by videoout
	calls map[string]int // op -> calls so far
	fails map[string]failSpec
	apis  map[libmpv.RenderContext]string
}

// failSpec makes calls number from, from+1, ... (1-based) of an op fail;
// count < 0 means every call from then on.
type failSpec struct{ from, count int }

func newLedger() *ledger {
	return &ledger{
		live:  map[string]int{},
		calls: map[string]int{},
		fails: map[string]failSpec{},
		apis:  map[libmpv.RenderContext]string{},
	}
}

// failOn makes the n-th and later calls (count of them, or all if count < 0)
// of op fail.
func (l *ledger) failOn(op string, n, count int) {
	l.mu.Lock()
	l.fails[op] = failSpec{n, count}
	l.mu.Unlock()
}

// clearFaults stops all injected failures.
func (l *ledger) clearFaults() {
	l.mu.Lock()
	l.fails = map[string]failSpec{}
	l.mu.Unlock()
}

// call counts op and reports whether it must fail.
func (l *ledger) call(op string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls[op]++
	f, ok := l.fails[op]
	if !ok {
		return false
	}
	n := l.calls[op]
	return n >= f.from && (f.count < 0 || n < f.from+f.count)
}

// count returns how many times op was called.
func (l *ledger) count(op string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls[op]
}

func (l *ledger) add(kind string, v uintptr, d int) {
	if v == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	k := fmt.Sprintf("%s:%#x", kind, v)
	l.live[k] += d
	if l.live[k] == 0 {
		delete(l.live, k)
	}
}

// leaks lists what is still held.
func (l *ledger) leaks() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for k, n := range l.live {
		out = append(out, fmt.Sprintf("%s=%d", k, n))
	}
	sort.Strings(out)
	return out
}

// assertNoLeaks fails t if anything is still held.
func (l *ledger) assertNoLeaks(t *testing.T) {
	t.Helper()
	if leaks := l.leaks(); len(leaks) > 0 {
		t.Errorf("leaked: %v", leaks)
	}
}

// renderAPI reads the MPV_RENDER_PARAM_API_TYPE string of params.
func renderAPI(params []libmpv.RenderParam) string {
	for _, p := range params {
		if p.Type == libmpv.RenderParamAPIType {
			b := (*byte)(p.Data)
			n := 0
			for *(*byte)(unsafe.Add(unsafe.Pointer(b), n)) != 0 {
				n++
			}
			return string(unsafe.Slice(b, n))
		}
	}
	return ""
}

// softwareRendererID is the Apple Software Renderer's renderer ID.
const softwareRendererID = 0x1020400

// instrument returns base with every creating, releasing or failing call
// going through l.
func (l *ledger) instrument(base *natives) *natives {
	n := *base
	n.choosePixelFormat = func(attrs []int32) (uintptr, int32) {
		if l.call("choosePixelFormat") {
			return 0, 10000 // kCGLBadAttribute
		}
		pix, code := base.choosePixelFormat(attrs)
		l.add("pixfmt", pix, 1)
		return pix, code
	}
	n.releasePixelFormat = func(pix uintptr) { l.add("pixfmt", pix, -1); base.releasePixelFormat(pix) }
	n.createContext = func(pix uintptr) (uintptr, int32) {
		if l.call("createContext") {
			return 0, 10004 // kCGLBadContext
		}
		ctx, code := base.createContext(pix)
		l.add("ctx", ctx, 1)
		return ctx, code
	}
	n.releaseContext = func(ctx uintptr) { l.add("ctx", ctx, -1); base.releaseContext(ctx) }
	n.setVirtualScreen = func(ctx uintptr, vs int32) int32 {
		if l.call("setVirtualScreen") {
			return 10007 // kCGLBadValue
		}
		return base.setVirtualScreen(ctx, vs)
	}
	n.currentRenderer = func(ctx uintptr) int32 {
		if l.call("currentRenderer") {
			return softwareRendererID
		}
		return base.currentRenderer(ctx)
	}
	n.genRenderbuffer = func() uint32 { v := base.genRenderbuffer(); l.add("rb", uintptr(v), 1); return v }
	n.deleteRenderbuffer = func(v uint32) { l.add("rb", uintptr(v), -1); base.deleteRenderbuffer(v) }
	n.genFramebuffer = func() uint32 { v := base.genFramebuffer(); l.add("fb", uintptr(v), 1); return v }
	n.deleteFramebuffer = func(v uint32) { l.add("fb", uintptr(v), -1); base.deleteFramebuffer(v) }
	n.checkFramebufferStatus = func() uint32 {
		if l.call("checkFramebufferStatus") {
			return 0x8CD6 // GL_FRAMEBUFFER_INCOMPLETE_ATTACHMENT
		}
		return base.checkFramebufferStatus()
	}
	n.getError = func() uint32 {
		if l.call("getError") {
			base.getError()
			return 0x0505 // GL_OUT_OF_MEMORY
		}
		return base.getError()
	}
	n.fenceSync = func() uintptr { s := base.fenceSync(); l.add("sync", s, 1); return s }
	n.deleteSync = func(s uintptr) { l.add("sync", s, -1); base.deleteSync(s) }
	n.clientWaitSync = func(s uintptr, timeout uint64) uint32 {
		if l.call("clientWaitSync") {
			return cgl.TIMEOUT_EXPIRED
		}
		return base.clientWaitSync(s, timeout)
	}

	n.createPixelBuffer = func(w, h int) (uintptr, int32) {
		if l.call("createPixelBuffer") {
			return 0, -6661 // kCVReturnInvalidArgument
		}
		pb, code := base.createPixelBuffer(w, h)
		l.add("cf", pb, 1)
		return pb, code
	}
	n.retain = func(o uintptr) uintptr { l.add("cf", o, 1); return base.retain(o) }
	n.release = func(o uintptr) { l.add("cf", o, -1); base.release(o) }
	n.createTextureCache = func(ctx, pix uintptr) (uintptr, int32) {
		if l.call("createTextureCache") {
			return 0, -6660 // kCVReturnError
		}
		c, code := base.createTextureCache(ctx, pix)
		l.add("cf", c, 1)
		return c, code
	}
	n.createTexture = func(cache, pb uintptr) (uintptr, int32) {
		if l.call("createTexture") {
			return 0, -6683 // kCVReturnPixelBufferNotOpenGLCompatible
		}
		tex, code := base.createTexture(cache, pb)
		l.add("cf", tex, 1)
		return tex, code
	}
	n.lockBase = func(pb uintptr) int32 {
		if l.call("lockBase") {
			return -6660
		}
		return base.lockBase(pb)
	}
	n.unlockBase = func(pb uintptr) int32 {
		code := base.unlockBase(pb)
		if l.call("unlockBase") && code == 0 {
			return -6660
		}
		return code
	}

	n.renderCreate = func(h libmpv.Handle, params []libmpv.RenderParam) (libmpv.RenderContext, int32) {
		api := renderAPI(params)
		if l.call("renderCreate:" + api) {
			return 0, -18 // MPV_ERROR_NOT_IMPLEMENTED
		}
		r, code := base.renderCreate(h, params)
		if r != 0 {
			l.add("render", uintptr(r), 1)
			l.mu.Lock()
			l.apis[r] = api
			l.mu.Unlock()
		}
		return r, code
	}
	n.renderRender = func(r libmpv.RenderContext, params []libmpv.RenderParam) int32 {
		l.mu.Lock()
		api := l.apis[r]
		l.mu.Unlock()
		if l.call("renderRender:" + api) {
			return -1 // MPV_ERROR_EVENT_QUEUE_FULL, any negative code
		}
		return base.renderRender(r, params)
	}
	n.renderFree = func(r libmpv.RenderContext) { l.add("render", uintptr(r), -1); base.renderFree(r) }
	return &n
}
