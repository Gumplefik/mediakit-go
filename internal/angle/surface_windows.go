// Ported from media_kit_video/windows/angle_surface_manager.cc (16ea556).
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT; see LICENSE.media_kit.

// Package angle renders OpenGL ES into a pair of shared D3D11 textures.
package angle

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

const end = 0x3038 // EGL_NONE
var egl struct {
	createDevice                   func(uint32, unsafe.Pointer, uintptr) uintptr
	releaseDevice                  func(uintptr) int32
	getProc                        func(string) uintptr
	platform                       func(uint32, uintptr, *int32) uintptr
	init                           func(uintptr, uintptr, uintptr) int32
	choose                         func(uintptr, *int32, *uintptr, int32, *int32) int32
	context                        func(uintptr, uintptr, uintptr, *int32) uintptr
	pbuffer                        func(uintptr, uint32, uintptr, uintptr, *int32) uintptr
	current                        func(uintptr, uintptr, uintptr, uintptr) int32
	destroySurface, destroyContext func(uintptr, uintptr) int32
	terminate                      func(uintptr) int32
	finish                         func()
	callback                       uintptr
}

var load = sync.OnceValue(func() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for _, lib := range []struct {
		name    string
		symbols map[string]any
	}{
		{"libGLESv2.dll", map[string]any{"glFinish": &egl.finish}},
		{"libEGL.dll", map[string]any{"eglGetProcAddress": &egl.getProc, "eglInitialize": &egl.init, "eglChooseConfig": &egl.choose, "eglCreateContext": &egl.context, "eglCreatePbufferFromClientBuffer": &egl.pbuffer, "eglMakeCurrent": &egl.current, "eglDestroySurface": &egl.destroySurface, "eglDestroyContext": &egl.destroyContext, "eglTerminate": &egl.terminate}},
	} {
		dll, err := syscall.LoadDLL(filepath.Join(filepath.Dir(exe), lib.name))
		if err != nil {
			return err
		}
		for name, fn := range lib.symbols {
			p, err := dll.FindProc(name)
			if err != nil {
				return err
			}
			purego.RegisterFunc(fn, p.Addr())
			if name == "eglGetProcAddress" {
				getProcAddr = p.Addr()
			}
		}
	}
	p := egl.getProc("eglGetPlatformDisplayEXT")
	if p == 0 {
		return errors.New("missing eglGetPlatformDisplayEXT")
	}
	purego.RegisterFunc(&egl.platform, p)
	create, release := egl.getProc("eglCreateDeviceANGLE"), egl.getProc("eglReleaseDeviceANGLE")
	if create != 0 && release != 0 {
		purego.RegisterFunc(&egl.createDevice, create)
		purego.RegisterFunc(&egl.releaseDevice, release)
	}
	egl.callback = syscall.NewCallback(func(_ uintptr, name uintptr) uintptr {
		return resolve(name)
	})
	return nil
})

// resolve takes the same native string pointer as mpv's get_proc_address.
func resolve(name uintptr) uintptr {
	addr, _, _ := syscall.SyscallN(getProcAddr, name)
	return addr
}

var getProcAddr uintptr

// EGL displays are shared across players, contexts and textures are per output.
var displays struct {
	sync.Mutex
	id    uintptr
	users int
}

func acquire() uintptr {
	displays.Lock()
	defer displays.Unlock()
	if displays.users == 0 {
		for _, attrs := range [][]int32{
			{0x3203, 0x3208, 0x320f, 1, end},
			{0x3203, 0x3208, 0x3204, 9, 0x3205, 3, 0x320f, 1, end},
			{0x3203, 0x3207, 0x3209, 0x320a, end},
		} {
			d := egl.platform(0x3202, 0, &attrs[0])
			if d != 0 && egl.init(d, 0, 0) != 0 {
				displays.id = d
				break
			}
		}
	}
	if displays.id != 0 {
		displays.users++
	}
	return displays.id
}

type Surface struct {
	luid                              uint64
	eglDevice                         uintptr
	externalOutput                    bool
	device, ctx                       *object
	internal, public                  texture
	display, config, context, surface uintptr
}

func New(w, h int) (*Surface, error) { return newSurface(w, h, false, 0) }

// NewTarget leaves publication to a separate pool of keyed NT textures.
func NewTarget(w, h int, luid uint64) (*Surface, error) { return newSurface(w, h, true, luid) }
func (s *Surface) LUID() uint64                         { return s.luid }

func newSurface(w, h int, external bool, luid uint64) (*Surface, error) {
	if err := load(); err != nil {
		return nil, err
	}
	s := &Surface{externalOutput: external}
	if err := s.deviceInit(luid); err != nil {
		return nil, err
	}
	if err := s.setup(w, h); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Surface) setup(w, h int) error {
	if s.externalOutput {
		// EGL_EXT_platform_device ties ANGLE to the exact D3D11 device. Each
		// output owns its display, including when players use different GPUs.
		if egl.createDevice == nil {
			return errors.New("ANGLE D3D11 device binding unavailable")
		}
		s.eglDevice = egl.createDevice(0x33a1, unsafe.Pointer(s.device), 0)
		if s.eglDevice == 0 {
			return errors.New("eglCreateDeviceANGLE failed")
		}
		s.display = egl.platform(0x313f, s.eglDevice, nil)
		if s.display != 0 && egl.init(s.display, 0, 0) == 0 {
			return errors.New("eglInitialize(device) failed")
		}
	} else {
		s.display = acquire()
	}
	if s.display == 0 {
		return errors.New("eglInitialize failed")
	}
	attrs := []int32{0x3024, 8, 0x3023, 8, 0x3022, 8, 0x3021, 8, 0x3025, 8, 0x3026, 8, 0x3033, 1, 0x3040, 4, end}
	var count int32
	if egl.choose(s.display, &attrs[0], &s.config, 1, &count) == 0 || count == 0 {
		return errors.New("eglChooseConfig failed")
	}
	s.context = egl.context(s.display, s.config, 0, &[]int32{0x3098, 2, end}[0])
	if s.context == 0 {
		return errors.New("eglCreateContext failed")
	}
	return s.Resize(w, h)
}

func (s *Surface) Resize(w, h int) error {
	a, err := s.texture(w, h)
	if err != nil {
		return err
	}
	var b texture
	if !s.externalOutput {
		b, err = s.texture(w, h)
	}
	if err != nil {
		a.obj.release()
		return err
	}
	attrs := []int32{0x3057, int32(w), 0x3056, int32(h), 0x3081, 0x305f, 0x3080, 0x305e, end}
	p := egl.pbuffer(s.display, 0x3200, a.handle, s.config, &attrs[0])
	if p == 0 {
		a.obj.release()
		b.obj.release()
		return errors.New("eglCreatePbufferFromClientBuffer failed")
	}
	// Keep layer 2's context current for the whole render-thread lifetime.
	// On failure EGL leaves the previous binding intact, including for Free.
	if s.externalOutput && egl.current(s.display, p, p, s.context) == 0 {
		egl.destroySurface(s.display, p)
		a.obj.release()
		return errors.New("eglMakeCurrent on new target failed")
	}
	s.clear()
	s.internal, s.public, s.surface = a, b, p
	return nil
}

func (s *Surface) ProcCallback() uintptr { return egl.callback }

func (s *Surface) MakeCurrent() error {
	if egl.current(s.display, s.surface, s.surface, s.context) == 0 {
		return errors.New("eglMakeCurrent failed")
	}
	return nil
}

func (s *Surface) ClearCurrent() { egl.current(s.display, 0, 0, 0) }

func (s *Surface) Draw(f func() error) error {
	if err := s.MakeCurrent(); err != nil {
		return err
	}
	defer s.ClearCurrent()
	err := f()
	egl.finish()
	return err
}

func (s *Surface) clear() {
	if s.surface != 0 {
		egl.destroySurface(s.display, s.surface)
	}
	s.internal.obj.release()
	s.public.obj.release()
}

func (s *Surface) Close() {
	s.clear()
	if s.context != 0 {
		egl.destroyContext(s.display, s.context)
	}
	if s.eglDevice != 0 {
		if s.display != 0 {
			egl.terminate(s.display)
		}
		egl.releaseDevice(s.eglDevice)
	} else if s.display != 0 {
		displays.Lock()
		displays.users--
		if displays.users == 0 {
			egl.terminate(s.display)
			displays.id = 0
		}
		displays.Unlock()
	}
	s.ctx.release()
	s.device.release()
	*s = Surface{}
}
