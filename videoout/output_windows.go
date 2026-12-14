package videoout

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/angle"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

type natives struct {
	newTarget    func(int, int, uint64) (*angle.Surface, error)
	record       func(uint64, bool, error) // optional per-storage test ledger
	resizeTarget func(*angle.Surface, int, int) error
	publish      func(*angle.Surface, *angle.Shared) error
}

func realNatives() *natives {
	return &natives{newTarget: angle.NewTarget, publish: (*angle.Surface).Publish, resizeTarget: (*angle.Surface).Resize}
}

func loadNatives() error { return nil } // Load ANGLE lazily so SWOnly needs no EGL DLLs.
func defaultHWDec(p Path) string {
	if p == PathHW {
		return "auto-safe"
	}
	return "auto-copy"
}

type winRenderer struct {
	ctx       libmpv.RenderContext
	surface   *angle.Surface
	frames    *frames
	nat       *natives
	pool      []*slot
	idle      [][]*slot
	next, rot int
	scratch   []byte
}

func (o *Output) createRenderer(p Path) error {
	o.fails, o.halted, o.force = 0, true, false
	r := &winRenderer{frames: o.frames, nat: o.nat}
	var err error
	if p == PathHW {
		r.surface, err = o.nat.newTarget(1, 1, o.opt.GPURegistryID)
		if err != nil {
			return err
		}
		err = r.createGLContext(o.c)
	} else {
		r.ctx, err = o.c.NewSWRender()
	}
	if err != nil {
		r.close()
		return err
	}
	if r.surface != nil {
		o.log.Info("videoout: HW renderer created", "luid", r.surface.LUID())
	} else {
		o.log.Info("videoout: SW renderer created")
	}
	r.ctx.SetUpdateFunc(o.update)
	o.r = r
	return nil
}

func (r *winRenderer) createGLContext(h libmpv.Handle) error {
	api := []byte("opengl\x00")
	init := libmpv.OpenGLInitParams{GetProcAddress: r.surface.ProcCallback()}
	ctx, code := h.RenderContextCreateRaw([]libmpv.RenderParam{
		{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{Type: libmpv.RenderParamOpenGLInitParams, Data: unsafe.Pointer(&init)}, {},
	})
	if code < 0 || ctx == 0 {
		return fmt.Errorf("mpv OpenGL context: %d", code)
	}
	r.ctx = ctx
	return nil
}

// The locked render thread keeps its EGL context bound until mpv is freed.
func (o *Output) beginFrame() error { return nil }
func (o *Output) endFrame()         {}

func (r *winRenderer) path() Path {
	if r.surface != nil {
		return PathHW
	}
	return PathSW
}

func (r *winRenderer) update() (bool, error) { return r.ctx.Update()&libmpv.UpdateFrame != 0, nil }

func (r *winRenderer) skip() error {
	skip := int32(1)
	if code := r.ctx.RenderRaw([]libmpv.RenderParam{{Type: libmpv.RenderParamSkipRendering, Data: unsafe.Pointer(&skip)}, {}}); code < 0 {
		return fmt.Errorf("mpv skip: %d", code)
	}
	return nil
}

func dropPool(pool []*slot) {
	for _, s := range pool {
		if s.retired != nil {
			close(s.retired)
		}
		s.drop()
	}
}

func (r *winRenderer) resize(w, h, rot int) error {
	// Reject oversized or overflowing requests before allocating three buffers.
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || w*h > 8192*4320 {
		return fmt.Errorf("invalid or excessive frame size %dx%d", w, h)
	}
	pool, err := r.takePool(w, h)
	if err != nil {
		return err
	}
	if r.surface != nil {
		if err := r.nat.resizeTarget(r.surface, w, h); err != nil {
			dropPool(pool)
			return err
		}
	}
	r.retirePool()
	r.pool, r.next, r.rot = pool, 0, rot
	if rot == 0 {
		r.scratch = nil
	} else if len(r.scratch) != w*h*4 {
		r.scratch = make([]byte, w*h*4)
	}
	return nil
}

// Keep the two most recent GPU sizes for interactive resizing. Bound the
// combined idle pixel storage to 32 MiB. Never retain a second 4K pool.
func (r *winRenderer) retirePool() {
	if len(r.pool) == 0 {
		return
	}
	if r.surface == nil {
		dropPool(r.pool)
		return
	}
	bytes := func(pool []*slot) int { return len(pool) * pool[0].w * pool[0].h * 4 }
	const budget = 32 << 20
	if bytes(r.pool) > budget {
		dropPool(r.pool)
		return
	}
	r.idle = append(r.idle, r.pool)
	for len(r.idle) > 2 || len(r.idle) == 2 && bytes(r.idle[0])+bytes(r.idle[1]) > budget {
		dropPool(r.idle[0])
		r.idle[0] = nil
		r.idle = r.idle[1:]
	}
}

func (r *winRenderer) takePool(w, h int) ([]*slot, error) {
	for i, p := range r.idle {
		if p[0].w == w && p[0].h == h {
			r.idle = slices.Delete(r.idle, i, i+1)
			return p, nil
		}
	}
	pool := make([]*slot, 0, buffersPerSize)
	for range buffersPerSize {
		s := &slot{id: nextStorageID.Add(1), w: w, h: h}
		s.refs.Store(1)
		if r.surface != nil {
			var err error
			s.retired = make(chan struct{})
			s.record = r.nat.record
			s.luid = r.surface.LUID()
			s.gpu, err = r.surface.NewShared(w, h)
			if err != nil {
				dropPool(pool)
				return nil, err
			}
			if s.record != nil {
				s.record(s.id, true, nil)
			}
		} else {
			s.data = make([]byte, w*h*4)
		}
		pool = append(pool, s)
	}
	return pool, nil
}

func (r *winRenderer) render() error {
	if len(r.pool) == 0 {
		return errUnsized
	}
	drawn := false
	for range r.pool {
		s := r.pool[r.next]
		r.next = (r.next + 1) % len(r.pool)
		// A slot with only the pool reference cannot be newly leased.
		if s.refs.Load() != 1 {
			continue
		}
		if r.surface != nil {
			if !drawn {
				fbo := libmpv.OpenGLFBO{W: int32(s.w), H: int32(s.h)}
				if code := r.ctx.RenderRaw([]libmpv.RenderParam{{Type: libmpv.RenderParamOpenGLFBO, Data: unsafe.Pointer(&fbo)}, {}}); code < 0 {
					return fmt.Errorf("mpv render: %d", code)
				}
				drawn = true
			}
			err := r.nat.publish(r.surface, s.gpu)
			if errors.Is(err, angle.ErrBusy) {
				continue
			}
			if err != nil {
				return err
			}
		} else {
			w, h := s.w, s.h
			dst := unsafe.Pointer(&s.data[0])
			src := dst
			if r.rot != 0 {
				src = unsafe.Pointer(&r.scratch[0])
			}
			if r.rot == 90 || r.rot == 270 {
				w, h = h, w
			}
			if err := r.ctx.RenderSW(w, h, w*4, "bgr0", src); err != nil {
				return err
			}
			rotateBGRA(dst, s.w*4, src, w*4, w, h, r.rot)
		}
		r.frames.publish(s)
		return nil
	}
	return errBusy
}

func (r *winRenderer) close() {
	if r.ctx != 0 {
		r.ctx.SetUpdateFunc(nil)
		r.ctx.Free()
		r.ctx = 0
	}
	dropPool(r.pool)
	r.pool = nil
	for _, p := range r.idle {
		dropPool(p)
	}
	r.idle = nil
	if r.surface != nil {
		r.surface.ClearCurrent()
		r.surface.Close()
	}
}
