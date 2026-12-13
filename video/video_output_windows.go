// Ported from media_kit_video/windows/video_output.cc (16ea556).
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT; see LICENSE.media_kit.

package video

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/angle"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// WindowsFrame is valid only during ReadFrame. Handle is a borrowed legacy
// DXGI handle (OpenSharedResource, never CloseHandle). Otherwise RGB0 holds
// tightly packed software pixels, with the fourth byte unused.
type WindowsFrame struct {
	Width, Height int
	Handle        uintptr
	RGB0          []byte
}

// WindowsTexture is registered for each size. ReadFrame returns false for
// retired textures. The consumer must not reenter the manager in its callback.
type WindowsTexture struct {
	out  *winOutput
	w, h int
}

func (t *WindowsTexture) CopyPixelBuffer() uintptr { return 0 }
func (t *WindowsTexture) ReadFrame(use func(WindowsFrame)) bool {
	o := t.out
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.tex != t {
		return false
	}
	f := WindowsFrame{Width: t.w, Height: t.h}
	if o.gpu != nil {
		f.Handle = o.gpu.Read()
	} else {
		f.RGB0 = o.pixels[: 4*t.w*t.h : 4*t.w*t.h]
	}
	use(f)
	return true
}

type winOutput struct {
	handle MPVHandle
	cfg    VideoOutputConfiguration
	queue  *SerialQueue
	id     int64
	mu     sync.Mutex // excludes host reads during render, resize and destruction
	tex    *WindowsTexture
	gpu    *angle.Surface
	pixels []byte
	ctx    libmpv.RenderContext
}

func (o *winOutput) init() error {
	if o.handle == 0 {
		return errors.New("video: nil mpv handle")
	}
	if o.cfg.EnableHardwareAcceleration {
		if err := o.initGPU(); err == nil {
			return nil
		} else {
			log.Printf("media_kit: %v, trying software", err)
		}
	}
	ctx, err := o.handle.NewSWRender()
	if err != nil {
		return err
	}
	o.ctx = ctx
	o.pixels = make([]byte, 1920*1080*4)
	return nil
}

func (o *winOutput) initGPU() error {
	g, err := angle.New(1, 1)
	if err != nil {
		return err
	}
	err = g.Draw(func() error {
		api := [7]byte{'o', 'p', 'e', 'n', 'g', 'l', 0}
		init := libmpv.OpenGLInitParams{GetProcAddress: g.ProcCallback()}
		ctx, code := o.handle.RenderContextCreateRaw([]libmpv.RenderParam{
			{Type: libmpv.RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
			{Type: libmpv.RenderParamOpenGLInitParams, Data: unsafe.Pointer(&init)}, {},
		})
		if code < 0 || ctx == 0 {
			return fmt.Errorf("mpv OpenGL: %d", code)
		}
		o.ctx = ctx
		return nil
	})
	if err != nil {
		g.Close()
		return err
	}
	o.gpu = g
	return nil
}

func (o *winOutput) resize(w, h int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.gpu != nil && (o.tex != nil || w != 1 || h != 1) {
		if err := o.gpu.Resize(w, h); err != nil {
			return err
		}
	}
	o.tex = &WindowsTexture{o, w, h}
	return nil
}

func (o *winOutput) draw() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	w, h := o.tex.w, o.tex.h
	if o.gpu == nil {
		o.ctx.Update()
		return o.ctx.RenderSW(w, h, w*4, "rgb0", unsafe.Pointer(&o.pixels[0]))
	}
	return o.gpu.Draw(func() error {
		o.ctx.Update()
		fbo := libmpv.OpenGLFBO{W: int32(w), H: int32(h)}
		code := o.ctx.RenderRaw([]libmpv.RenderParam{{Type: libmpv.RenderParamOpenGLFBO, Data: unsafe.Pointer(&fbo)}, {}})
		if code < 0 {
			return fmt.Errorf("mpv OpenGL render: %d", code)
		}
		return nil
	})
}

func (o *winOutput) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.tex = nil
	if o.ctx != 0 {
		o.ctx.SetUpdateFunc(nil)
		if o.gpu != nil {
			if err := o.gpu.Draw(func() error { o.ctx.Free(); return nil }); err != nil {
				log.Print(err)
				o.ctx.Free()
			}
		} else {
			o.ctx.Free()
		}
	}
	if o.gpu != nil {
		o.gpu.Close()
	}
	o.pixels = nil
}
