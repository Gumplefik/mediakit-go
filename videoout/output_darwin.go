package videoout

func defaultHWDec(p Path) string {
	if p == PathHW {
		return "videotoolbox"
	}
	return "videotoolbox-copy"
}

func (o *Output) beginFrame() error {
	if hw, ok := o.r.(*hwRenderer); ok {
		return hw.makeCurrent()
	}
	return nil
}

func (o *Output) endFrame() {
	if hw, ok := o.r.(*hwRenderer); ok {
		hw.nat.setCurrentContext(0)
	}
}

// createRenderer makes p's renderer. Render thread.
func (o *Output) createRenderer(p Path) error {
	var err error
	switch p {
	case PathHW:
		var r *hwRenderer
		if r, err = newHW(o.nat, o.log, o.frames, o.c, o.opt.GPURegistryID, o.update); err == nil {
			r.closing = &o.closed
			o.r = r
		}
	case PathSW:
		var r *swRenderer
		if r, err = newSW(o.nat, o.log, o.frames, o.c, o.update); err == nil {
			o.r = r
		}
	}
	o.fails, o.halted, o.force = 0, true, false
	return err
}

// CopyPixelBuffer returns the latest frame, a CVPixelBufferRef (32BGRA,
// IOSurface-backed) retained once for the caller, who must CFRelease it;
// or 0 if there is none yet. The frame stays valid as long as it is held.
func (o *Output) CopyPixelBuffer() uintptr { return o.frames.copy() }

// SetGPU moves the HW path to the GPU with this IORegistry ID (Metal's
// MTLDevice.registryID), for example when the window moves to a display on
// another GPU. It does nothing on the SW path.
func (o *Output) SetGPU(registryID uint64) error {
	if o.closed.Load() {
		return ErrClosed
	}
	err := ErrClosed
	o.do(func() {
		if o.r == nil {
			err = o.Err()
			return
		}
		err = nil
		if hw, ok := o.r.(*hwRenderer); ok {
			err = hw.setGPU(registryID)
		}
		if err == nil {
			o.redraw()
		}
	})
	return err
}
