// Ported from media_kit_video/windows/video_output_manager.cc and video_output.cc (16ea556).
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT; see LICENSE.media_kit.

package video

import (
	"log"
	"sync/atomic"

	"github.com/Gumplefik/mediakit-go/internal/geom"
)

// VideoOutputManager owns one render thread per player. Call on main.
type VideoOutputManager struct {
	registry TextureRegistry
	main     Dispatcher
	onResize ResizeFunc
	outputs  map[int64]*winOutput
}

func NewVideoOutputManager(reg TextureRegistry, main Dispatcher, resize ResizeFunc) *VideoOutputManager {
	return &VideoOutputManager{reg, main, resize, make(map[int64]*winOutput)}
}
func (m *VideoOutputManager) dispatcher() Dispatcher { return m.main }
func (m *VideoOutputManager) Create(h int64, cfg VideoOutputConfiguration) {
	if err := m.start(h, cfg)(); err != nil {
		log.Print(err)
	}
}
func (m *VideoOutputManager) start(h int64, cfg VideoOutputConfiguration) func() error {
	if m.outputs[h] != nil {
		return func() error { return nil }
	}
	cfg.Width, cfg.Height = geom.CopyDimension(cfg.Width), geom.CopyDimension(cfg.Height)
	o := &winOutput{handle: MPVHandle(h), cfg: cfg, queue: NewSerialQueue()}
	var err error
	o.queue.Sync(func() { err = o.init() })
	if err == nil {
		m.outputs[h] = o
		err = m.resize(o, MPVVideoOutParams{Dw: 1, Dh: 1})
	}
	if err != nil {
		delete(m.outputs, h)
		o.queue.Sync(o.close)
		o.queue.Close()
		return func() error { return err }
	}
	var pending atomic.Bool
	o.ctx.SetUpdateFunc(func() {
		if !pending.CompareAndSwap(false, true) {
			return
		}
		m.main.Async(func() {
			pending.Store(false)
			if m.outputs[h] != o {
				return
			}
			m.render(o)
		})
	})
	return func() error { return nil }
}

func (m *VideoOutputManager) resize(o *winOutput, p MPVVideoOutParams) error {
	w, h, err := windowsDimensions(o.cfg, p, o.gpu == nil)
	if err != nil {
		return err
	}
	old := o.tex
	if old != nil && old.w == w && old.h == h {
		return nil
	}
	o.queue.Sync(func() { err = o.resize(w, h) })
	if err != nil {
		return err
	}
	if old != nil {
		m.registry.Unregister(o.id)
	}
	o.id = m.registry.Register(o.tex)
	if m.onResize != nil {
		m.onResize(int64(o.handle), o.id, float64(w), float64(h))
	}
	return nil
}

func (m *VideoOutputManager) render(o *winOutput) {
	p := GetVideoOutParams(o.handle)
	if p.Dw > 0 && p.Dh > 0 {
		if err := m.resize(o, p); err != nil {
			log.Print(err)
		}
	}
	if m.outputs[int64(o.handle)] != o {
		return
	}
	var err error
	o.queue.Sync(func() { err = o.draw() })
	if err != nil {
		log.Print(err)
		return
	}
	m.registry.TextureFrameAvailable(o.id)
}

func (m *VideoOutputManager) SetSize(h int64, w, height *int64) {
	if o := m.outputs[h]; o != nil {
		o.cfg.Width, o.cfg.Height = geom.CopyDimension(w), geom.CopyDimension(height)
		m.render(o)
	}
}
func (m *VideoOutputManager) Dispose(h int64) {
	if o := m.outputs[h]; o != nil {
		delete(m.outputs, h)
		m.registry.Unregister(o.id)
		o.queue.Sync(o.close)
		o.queue.Close()
	}
}
