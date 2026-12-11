package videoout

import (
	"fmt"
	"log/slog"
	"runtime"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// swBuffer is one pixel buffer mpv's software renderer draws into.
type swBuffer struct {
	pb   uintptr
	base int
}

// swRenderer is the SW path: mpv's software renderer ("sw" render API)
// writing bgr0 into pixel buffers. mpv's software renderer ignores
// rotation, so with a rotation the picture is rendered upright at the
// unrotated size into scratch memory and rotated here. The Output sets
// video-rotate=no while this path is used: mpv 0.36 aborts rendering a
// rotated video in software otherwise.
type swRenderer struct {
	nat    *natives
	log    *slog.Logger
	frames *frames

	mpv       libmpv.RenderContext
	updateCtx uintptr

	bufs    []*swBuffer
	w, h    int // displayed size, the buffers'
	rot     int // clockwise rotation applied here
	scratch []byte
	next    int
}

// newSW creates the SW renderer on h. Every later call must come from the
// same thread (mpv requires the render calls to be serialized).
func newSW(nat *natives, log *slog.Logger, fr *frames, h libmpv.Handle, update func()) (_ *swRenderer, err error) {
	r := &swRenderer{nat: nat, log: log, frames: fr}
	defer func() {
		if err != nil {
			r.close()
		}
	}()
	api := []byte("sw\x00")
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{},
	}
	var code int32
	r.mpv, code = nat.renderCreate(h, params)
	runtime.KeepAlive(api)
	if code < 0 || r.mpv == 0 {
		r.mpv = 0
		return nil, fmt.Errorf("mpv_render_context_create(sw): %s (%d)", libmpv.ErrorString(int(code)), code)
	}
	var cb uintptr
	cb, r.updateCtx = registerUpdate(update)
	nat.renderSetUpdate(r.mpv, cb, r.updateCtx)
	log.Info("videoout: SW renderer created")
	return r, nil
}

func (r *swRenderer) update() (bool, error) {
	return r.nat.renderUpdate(r.mpv)&libmpv.UpdateFrame != 0, nil
}

func (r *swRenderer) path() Path { return PathSW }

func (r *swRenderer) setGPU(uint64) error { return nil }

// resize replaces the buffers with buffersPerSize new ones of w x h, the
// displayed size; rot is the rotation to apply. On failure the old buffers
// stay.
func (r *swRenderer) resize(w, h, rot int) error {
	if w == r.w && h == r.h && rot == r.rot && len(r.bufs) > 0 {
		return nil
	}
	bufs := make([]*swBuffer, 0, buffersPerSize)
	for range buffersPerSize {
		pb, code := r.nat.createPixelBuffer(w, h)
		if code != 0 || pb == 0 {
			for _, b := range bufs {
				r.nat.release(b.pb)
			}
			return fmt.Errorf("CVPixelBufferCreate(%dx%d): %d", w, h, code)
		}
		bufs = append(bufs, &swBuffer{pb: pb, base: r.nat.retainCount(pb)})
	}
	for _, b := range r.bufs {
		r.nat.release(b.pb)
	}
	r.bufs, r.w, r.h, r.rot, r.next = bufs, w, h, rot, 0
	r.scratch = nil
	if rot != 0 {
		r.scratch = make([]byte, w*h*4)
	}
	r.log.Debug("videoout: SW buffers resized", "width", w, "height", h, "rotate", rot)
	return nil
}

// render draws the current frame into a free buffer and publishes it.
func (r *swRenderer) render() error {
	if len(r.bufs) == 0 {
		return errUnsized
	}
	var b *swBuffer
	for i := range r.bufs {
		c := r.bufs[(r.next+i)%len(r.bufs)]
		if free(r.nat, c.pb, c.base) {
			b = c
			r.next = (r.next + i + 1) % len(r.bufs)
			break
		}
	}
	if b == nil {
		return errBusy
	}
	if code := r.nat.lockBase(b.pb); code != 0 {
		return fmt.Errorf("CVPixelBufferLockBaseAddress: %d", code)
	}
	base := r.nat.baseAddress(b.pb)
	stride := r.nat.bytesPerRow(b.pb)
	if base == nil {
		r.nat.unlockBase(b.pb)
		return fmt.Errorf("CVPixelBufferGetBaseAddress: nil")
	}

	// mpv draws the unrotated picture.
	dst, dstStride, rw, rh := base, stride, r.w, r.h
	if r.rot != 0 {
		dst, dstStride = unsafe.Pointer(&r.scratch[0]), r.w*4
		if r.rot == 90 || r.rot == 270 {
			rw, rh = r.h, r.w
			dstStride = rw * 4
		}
	}
	code := r.draw(dst, dstStride, rw, rh)
	if code >= 0 {
		// The bgr0 format does not set alpha, but the CVPixelBuffer is BGRA.
		rotateBGRA(base, stride, dst, dstStride, rw, rh, r.rot)
	}
	unlockCode := r.nat.unlockBase(b.pb)
	if code < 0 {
		return fmt.Errorf("mpv_render_context_render(sw): %s (%d)", libmpv.ErrorString(int(code)), code)
	}
	if unlockCode != 0 {
		return fmt.Errorf("CVPixelBufferUnlockBaseAddress: %d", unlockCode)
	}
	r.frames.publish(b.pb, r.w, r.h)
	return nil
}

func (r *swRenderer) skip() error { return skipFrame(r.nat, r.mpv, "sw") }

// draw has mpv render w x h bgr0 pixels at dst.
func (r *swRenderer) draw(dst unsafe.Pointer, stride, w, h int) int32 {
	size := [2]int32{int32(w), int32(h)}
	format := []byte("bgr0\x00")
	pitch := uintptr(stride)
	params := []libmpv.RenderParam{
		{Type: libmpv.RenderParamSWSize, Data: unsafe.Pointer(&size[0])},
		{Type: libmpv.RenderParamSWFormat, Data: unsafe.Pointer(&format[0])},
		{Type: libmpv.RenderParamSWStride, Data: unsafe.Pointer(&pitch)},
		{Type: libmpv.RenderParamSWPointer, Data: dst},
		{},
	}
	code := r.nat.renderRender(r.mpv, params)
	runtime.KeepAlive(&size)
	runtime.KeepAlive(format)
	runtime.KeepAlive(&pitch)
	return code
}

// close releases everything; it also undoes a partial newSW.
func (r *swRenderer) close() {
	if r.mpv != 0 {
		r.nat.renderSetUpdate(r.mpv, 0, 0)
		r.nat.renderFree(r.mpv)
		r.mpv = 0
	}
	if r.updateCtx != 0 {
		unregisterUpdate(r.updateCtx)
		r.updateCtx = 0
	}
	for _, b := range r.bufs {
		r.nat.release(b.pb)
	}
	r.bufs = nil
	r.scratch = nil
}
