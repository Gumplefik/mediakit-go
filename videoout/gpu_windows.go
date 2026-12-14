package videoout

import (
	"errors"
	"fmt"

	"github.com/Gumplefik/mediakit-go/internal/angle"
)

// Adapter describes a hardware DXGI adapter. LUIDs can change after reboot.
type Adapter = angle.Adapter

// Adapters enumerates DXGI hardware adapters, excluding software devices.
func Adapters() ([]Adapter, error) { return angle.Adapters() }

// ErrSuperseded means a newer adapter request replaced a queued switch.
var ErrSuperseded = errors.New("videoout: GPU request superseded")

type gpuRequest struct {
	luid uint64
	done chan struct{}
	err  error
}

// SetGPU switches to the window device's DXGI adapter LUID. Zero requests
// the system default. ModeAuto can recover from SW on a later SetGPU.
// Check Path after success: an unavailable adapter may have led to SW.
// The first new frame arrives asynchronously. Previously leased frames live
// until Release. ModeSWOnly never attempts hardware rendering.
func (o *Output) SetGPU(luid uint64) error {
	if o.closed.Load() {
		return ErrClosed
	}
	req := o.enqueueGPU(luid)
	select {
	case <-req.done:
		return req.err
	case <-o.controlDone:
		if err := o.Err(); err != nil {
			return err
		}
		return ErrClosed
	}
}

// Coalesce only pending requests. Never interrupt a context rebuild.
func (o *Output) enqueueGPU(luid uint64) *gpuRequest {
	f := o.frames
	f.mu.Lock()
	defer f.mu.Unlock()
	old := f.pending
	if old != nil && old.luid == luid {
		return old
	}
	req := &gpuRequest{luid: luid, done: make(chan struct{})}
	f.pending = req
	if old != nil {
		old.err = ErrSuperseded
		close(old.done)
		return req
	}
	o.post(func() {
		f.mu.Lock()
		next := f.pending
		f.pending = nil
		f.mu.Unlock()
		next.err = o.switchGPU(next.luid)
		close(next.done)
	})
	return req
}

func (o *Output) switchGPU(luid uint64) error {
	if o.closed.Load() {
		return ErrClosed
	}
	if err := o.Err(); err != nil {
		return err
	}
	if o.opt.Mode == ModeSWOnly {
		return nil
	}
	if o.Path() == PathHW {
		same := false
		o.do(func() {
			r, ok := o.r.(*winRenderer)
			same = ok && !o.halted && (o.opt.GPURegistryID == luid || r.surface.LUID() == luid)
		})
		if same {
			return nil
		}
	}
	o.log.Info("videoout: switching DXGI adapter", "luid", luid)
	o.opt.GPURegistryID = luid
	return o.replaceRenderer(PathHW, nil)
}

// ReportFrameError reports a permanent consumer-side failure, such as
// OpenSharedResource1 failing. Do not report temporary mutex contention.
// Only the current hardware pool may trigger fallback. The call queues
// work and never waits on the rendering thread.
func (o *Output) ReportFrameError(id uint64, cause error) {
	if cause != nil {
		o.forCurrentFrame(id, func() { o.pathFailed(PathHW, fmt.Errorf("shared frame %d: %w", id, cause)) })
	}
}

// ReportAdapter queues a switch for a mismatched consumer device.
// Reports from retired pools cannot override a later switch.
func (o *Output) ReportAdapter(id, luid uint64) {
	if luid != 0 {
		o.forCurrentFrame(id, func() { o.switchGPU(luid) })
	}
}

func (o *Output) forCurrentFrame(id uint64, apply func()) {
	if id == 0 || o.closed.Load() {
		return
	}
	o.post(func() {
		if o.Path() != PathHW || o.closed.Load() {
			return
		}
		current := false
		o.do(func() {
			if r, ok := o.r.(*winRenderer); ok {
				for _, s := range r.pool {
					if s.id == id {
						current = true
						break
					}
				}
			}
		})
		if current {
			apply()
		}
	})
}
