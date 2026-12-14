package videoout

import (
	"fmt"
	"log/slog"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cgl"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// fenceTimeout bounds the wait for the GPU to finish a frame.
const fenceTimeout = time.Second
const fencePollInterval = time.Millisecond
const firstFencePollDelay = 250 * time.Microsecond

// hwPixelFormatAttributes are layer 1's (OpenGLHelpers.swift, from mpv):
// AllowOfflineRenderers and SupportsAutomaticGraphicsSwitching keep a
// dual-GPU Mac from switching to its discrete GPU for this context.
func hwPixelFormatAttributes() []int32 {
	return []int32{
		cgl.PFAOpenGLProfile, cgl.OGLPVersion_3_2_Core,
		cgl.PFAAccelerated,
		cgl.PFADoubleBuffer,
		cgl.PFAColorSize, 64,
		cgl.PFAColorFloat,
		cgl.PFABackingStore,
		cgl.PFAAllowOfflineRenderers,
		cgl.PFASupportsAutomaticGraphicsSwitching,
		0,
	}
}

// hwBuffer is one IOSurface-backed pixel buffer with the CVOpenGLTexture
// and framebuffer mpv draws into.
type hwBuffer struct {
	pb, tex uintptr
	rb, fb  uint32
	base    int // pb's retain count when nobody else holds it
}

// hwRenderer is the HW path: mpv's OpenGL renderer on a CGL context of its
// own, drawing into IOSurface-backed pixel buffers. It is layer 1's
// TextureHW with every failure returned, the texture cache replaced on
// resize, a fence before a frame is published, and a choice of GPU.
type hwRenderer struct {
	nat     *natives
	log     *slog.Logger
	frames  *frames
	closing *atomic.Bool

	pix, ctx, cache uintptr
	mpv             libmpv.RenderContext
	updateCtx       uintptr

	renderers map[int32]rendererInfo // by masked renderer ID
	current   int32                  // masked renderer ID last rendered on

	bufs []*hwBuffer
	w, h int
	next int
}

// newHW creates the HW renderer on h. It must run on an OS-thread-locked
// goroutine (CGL's current context is per thread) that also makes every
// later call. update is called on an mpv thread when there may be a frame.
func newHW(nat *natives, log *slog.Logger, fr *frames, h libmpv.Handle, gpu uint64, update func()) (_ *hwRenderer, err error) {
	r := &hwRenderer{nat: nat, log: log, frames: fr, renderers: map[int32]rendererInfo{}}
	defer func() {
		if err != nil {
			r.close()
		}
	}()

	var code int32
	if r.pix, code = nat.choosePixelFormat(hwPixelFormatAttributes()); r.pix == 0 {
		return nil, fmt.Errorf("CGLChoosePixelFormat: no format (%d)", code)
	}
	if r.ctx, code = nat.createContext(r.pix); code != 0 || r.ctx == 0 {
		return nil, fmt.Errorf("CGLCreateContext: %s (%d)", cgl.ErrorString(code), code)
	}
	for _, ri := range nat.renderers() {
		r.renderers[ri.ID&cgl.RendererIDMatchingMask] = ri
	}
	if gpu != 0 {
		if err := r.setGPU(gpu); err != nil {
			// Not fatal: rendering on another GPU works, with a copy.
			log.Warn("videoout: GPU not selected; using the system's choice", "registryID", fmt.Sprintf("%#x", gpu), "err", err)
		}
	}
	if r.cache, code = nat.createTextureCache(r.ctx, r.pix); code != 0 || r.cache == 0 {
		return nil, fmt.Errorf("CVOpenGLTextureCacheCreate: %d", code)
	}

	if err := r.makeCurrent(); err != nil {
		return nil, err
	}
	defer nat.setCurrentContext(0)
	api := []byte("opengl\x00")
	init := libmpv.OpenGLInitParams{GetProcAddress: getProcAddress()}
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{Type: libmpv.RenderParamOpenGLInitParams, Data: unsafe.Pointer(&init)},
		{},
	}
	r.mpv, code = nat.renderCreate(h, params)
	runtime.KeepAlive(api)
	runtime.KeepAlive(&init)
	if code < 0 || r.mpv == 0 {
		r.mpv = 0
		return nil, fmt.Errorf("mpv_render_context_create(opengl): %s (%d)", libmpv.ErrorString(int(code)), code)
	}
	var cb uintptr
	cb, r.updateCtx = registerUpdate(update)
	nat.renderSetUpdate(r.mpv, cb, r.updateCtx)

	if err := r.checkRenderer(); err != nil {
		return nil, err
	}
	log.Info("videoout: HW renderer created", "gpu", nat.glRenderer(), "rendererID", fmt.Sprintf("%#x", r.current))
	return r, nil
}

func (r *hwRenderer) path() Path { return PathHW }

func (r *hwRenderer) makeCurrent() error {
	if code := r.nat.setCurrentContext(r.ctx); code != 0 {
		return fmt.Errorf("CGLSetCurrentContext: %s (%d)", cgl.ErrorString(code), code)
	}
	return nil
}

// update, render and skip share the context bound by Output.renderFrame.
func (r *hwRenderer) update() (bool, error) {
	return r.nat.renderUpdate(r.mpv)&libmpv.UpdateFrame != 0, nil
}

// checkRenderer fails if the context runs on a renderer that is not a
// hardware one: the pixel format lists Apple's software renderer too, which
// draws nothing for mpv. It logs a change of GPU. The context is current.
func (r *hwRenderer) checkRenderer() error {
	id := r.nat.currentRenderer(r.ctx) & cgl.RendererIDMatchingMask
	if id != r.current {
		if r.current != 0 {
			r.log.Info("videoout: HW renderer moved to another GPU", "gpu", r.nat.glRenderer(), "rendererID", fmt.Sprintf("%#x", id))
		}
		r.current = id
	}
	if ri, ok := r.renderers[id]; !ok || !ri.Accelerated {
		return fmt.Errorf("OpenGL runs on a software renderer (%#x)", id)
	}
	return nil
}

// setGPU switches the context to the virtual screen of the accelerated
// renderer with this registry ID.
func (r *hwRenderer) setGPU(registryID uint64) error {
	var want []int32
	for id, ri := range r.renderers {
		if ri.RegistryID == registryID && ri.Accelerated {
			want = append(want, id)
		}
	}
	if len(want) == 0 {
		return fmt.Errorf("no accelerated renderer has registry ID %#x", registryID)
	}
	for vs, id := range r.nat.virtualScreens(r.pix) {
		for _, w := range want {
			if id&cgl.RendererIDMatchingMask == w {
				if code := r.nat.setVirtualScreen(r.ctx, int32(vs)); code != 0 {
					return fmt.Errorf("CGLSetVirtualScreen(%d): %s (%d)", vs, cgl.ErrorString(code), code)
				}
				r.log.Info("videoout: GPU selected", "registryID", fmt.Sprintf("%#x", registryID), "virtualScreen", vs)
				return nil
			}
		}
	}
	return fmt.Errorf("the pixel format has no virtual screen for registry ID %#x", registryID)
}

// resize replaces the buffers with buffersPerSize new ones of w x h. On
// failure the old buffers stay.
func (r *hwRenderer) resize(w, h, _ int) error {
	if w == r.w && h == r.h && len(r.bufs) > 0 {
		return nil
	}
	n := r.nat
	if err := r.makeCurrent(); err != nil {
		return err
	}
	defer n.setCurrentContext(0)
	// Each size gets a texture cache of its own. A cache keeps memory for
	// every texture it ever made, even released and flushed (about one
	// buffer's worth each; 300 resizes held 100 MB), until the cache
	// itself is released. Layer 1 also kept the IOSurfaces themselves,
	// as it never flushed.
	cache, code := n.createTextureCache(r.ctx, r.pix)
	if code != 0 || cache == 0 {
		return fmt.Errorf("CVOpenGLTextureCacheCreate: %d", code)
	}
	bufs := make([]*hwBuffer, 0, buffersPerSize)
	for range buffersPerSize {
		b, err := r.newBuffer(cache, w, h)
		if err != nil {
			for _, b := range bufs {
				r.freeBuffer(b)
			}
			n.release(cache)
			return err
		}
		bufs = append(bufs, b)
	}
	for _, b := range r.bufs {
		r.freeBuffer(b)
	}
	n.flushTextureCache(r.cache)
	n.release(r.cache)
	r.cache = cache
	r.bufs, r.w, r.h, r.next = bufs, w, h, 0
	r.log.Debug("videoout: HW buffers resized", "width", w, "height", h)
	return nil
}

// newBuffer makes one buffer. The context is current.
func (r *hwRenderer) newBuffer(cache uintptr, w, h int) (_ *hwBuffer, err error) {
	n := r.nat
	b := &hwBuffer{}
	defer func() {
		if err != nil {
			r.freeBuffer(b)
		}
	}()
	var code int32
	if b.pb, code = n.createPixelBuffer(w, h); code != 0 || b.pb == 0 {
		return nil, fmt.Errorf("CVPixelBufferCreate(%dx%d): %d", w, h, code)
	}
	if b.tex, code = n.createTexture(cache, b.pb); code != 0 || b.tex == 0 {
		return nil, fmt.Errorf("CVOpenGLTextureCacheCreateTextureFromImage: %d", code)
	}
	b.rb = n.genRenderbuffer()
	n.bindRenderbuffer(b.rb)
	n.renderbufferStorage(cgl.DEPTH24_STENCIL8, int32(w), int32(h))
	n.bindRenderbuffer(0)

	name := n.textureName(b.tex)
	n.bindTexture(name)
	n.texParameteri(cgl.TEXTURE_MAG_FILTER, cgl.LINEAR)
	n.texParameteri(cgl.TEXTURE_MIN_FILTER, cgl.LINEAR)
	n.bindTexture(0)

	b.fb = n.genFramebuffer()
	n.bindFramebuffer(b.fb)
	n.framebufferTexture(name)
	n.framebufferRenderbuffer(b.rb)
	status := n.checkFramebufferStatus()
	n.bindFramebuffer(0)
	if status != cgl.FRAMEBUFFER_COMPLETE {
		return nil, fmt.Errorf("framebuffer incomplete (%#x)", status)
	}
	if e := n.getError(); e != 0 {
		return nil, fmt.Errorf("OpenGL error %#x creating a %dx%d buffer", e, w, h)
	}
	b.base = n.retainCount(b.pb)
	return b, nil
}

// freeBuffer releases what b holds. The context is current. A consumer
// holding b.pb keeps it valid; only the renderer's reference goes.
func (r *hwRenderer) freeBuffer(b *hwBuffer) {
	if b.fb != 0 {
		r.nat.deleteFramebuffer(b.fb)
	}
	if b.rb != 0 {
		r.nat.deleteRenderbuffer(b.rb)
	}
	if b.tex != 0 {
		r.nat.release(b.tex)
	}
	if b.pb != 0 {
		r.nat.release(b.pb)
	}
	*b = hwBuffer{}
}

// render draws the current frame into a free buffer, waits for the GPU to
// finish it, and publishes it.
func (r *hwRenderer) render() error {
	if len(r.bufs) == 0 {
		return errUnsized
	}
	b := r.pick()
	if b == nil {
		return errBusy
	}
	n := r.nat
	if err := r.checkRenderer(); err != nil {
		return err
	}

	n.bindFramebuffer(b.fb)
	fbo := libmpv.OpenGLFBO{FBO: int32(b.fb), W: int32(r.w), H: int32(r.h)}
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamOpenGLFBO, Data: unsafe.Pointer(&fbo)},
		{},
	}
	code := n.renderRender(r.mpv, params)
	runtime.KeepAlive(&fbo)
	n.bindFramebuffer(0)
	if code < 0 {
		return fmt.Errorf("mpv_render_context_render(opengl): %s (%d)", libmpv.ErrorString(int(code)), code)
	}
	if e := n.getError(); e != 0 {
		return fmt.Errorf("OpenGL error %#x after rendering", e)
	}
	// glFlush only submits the commands; a reader on another API or GPU
	// could see a half-drawn frame. Publish once the GPU has finished.
	sync := n.fenceSync()
	if sync == 0 {
		return fmt.Errorf("glFenceSync failed")
	}
	if err := r.waitFence(sync); err != nil {
		return err
	}
	r.frames.publish(b.pb, r.w, r.h)
	return nil
}

// A blocking glClientWaitSync can spin on macOS. Submit once, then
// yield between nonblocking checks. Only a signaled fence permits publication.
func (r *hwRenderer) waitFence(sync uintptr) error {
	n := r.nat
	defer n.deleteSync(sync)
	deadline := time.Now().Add(fenceTimeout)
	n.flush()
	// Most frames finish well within a millisecond. Check once sooner
	// before using the normal interval for a busy GPU.
	delay := firstFencePollDelay
	for time.Now().Before(deadline) {
		if r.closing != nil && r.closing.Load() {
			return ErrClosed
		}
		switch status := n.clientWaitSync(sync, 0); status {
		case cgl.ALREADY_SIGNALED, cgl.CONDITION_SATISFIED:
			return nil
		case cgl.TIMEOUT_EXPIRED:
			time.Sleep(min(delay, time.Until(deadline)))
			delay = fencePollInterval
		default:
			return fmt.Errorf("waiting for the GPU to finish a frame: %#x", status)
		}
	}
	return fmt.Errorf("GPU fence timed out after %s", fenceTimeout)
}

func (r *hwRenderer) skip() error {
	return skipFrame(r.nat, r.mpv, "opengl")
}

// pick returns the next buffer nobody else holds, or nil.
func (r *hwRenderer) pick() *hwBuffer {
	for i := range r.bufs {
		b := r.bufs[(r.next+i)%len(r.bufs)]
		if free(r.nat, b.pb, b.base) {
			r.next = (r.next + i + 1) % len(r.bufs)
			return b
		}
	}
	return nil
}

// close releases everything newHW made, in reverse order; it also undoes a
// partial newHW.
func (r *hwRenderer) close() {
	n := r.nat
	if r.ctx != 0 {
		n.setCurrentContext(r.ctx)
		if r.mpv != 0 {
			n.renderSetUpdate(r.mpv, 0, 0)
			n.renderFree(r.mpv)
			r.mpv = 0
		}
		for _, b := range r.bufs {
			r.freeBuffer(b)
		}
		r.bufs = nil
		n.setCurrentContext(0)
	}
	if r.updateCtx != 0 {
		unregisterUpdate(r.updateCtx)
		r.updateCtx = 0
	}
	if r.cache != 0 {
		n.flushTextureCache(r.cache)
		n.release(r.cache)
		r.cache = 0
	}
	if r.ctx != 0 {
		n.releaseContext(r.ctx)
		r.ctx = 0
	}
	if r.pix != 0 {
		n.releasePixelFormat(r.pix)
		r.pix = 0
	}
}
