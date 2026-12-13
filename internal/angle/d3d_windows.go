// Ported from media_kit_video/windows/angle_surface_manager.cc (16ea556).
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT; see LICENSE.media_kit.

package angle

import (
	"fmt"
	"syscall"
	"unsafe"
)

type object struct{ methods *[112]uintptr }

//go:uintptrescapes
func (o *object) call(index int, args ...uintptr) uintptr {
	v, _, _ := syscall.SyscallN(o.methods[index], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return v
}
func (o *object) release() {
	if o != nil {
		o.call(2)
	}
}

type texture struct {
	obj    *object
	handle uintptr
}

var createDevice = syscall.NewLazyDLL("d3d11.dll").NewProc("D3D11CreateDevice")

func (s *Surface) deviceInit(luid uint64) error {
	if err := createDevice.Find(); err != nil {
		return fmt.Errorf("D3D11CreateDevice: %w", err)
	}
	var adapter *object
	driver := uintptr(1)
	if luid != 0 {
		_, a, err := enumerate(luid)
		if err != nil {
			return err
		}
		adapter = a
		defer adapter.release()
		driver = 0 // D3D_DRIVER_TYPE_UNKNOWN for explicit adapters
	}
	// D3D_DRIVER_TYPE_HARDWARE, D3D11_SDK_VERSION
	levels := [...]uint32{0xb000, 0xa100, 0xa000, 0x9300}
	var device, ctx *object
	hr, _, _ := createDevice.Call(uintptr(unsafe.Pointer(adapter)), driver, 0, 0, uintptr(unsafe.Pointer(&levels[0])), uintptr(len(levels)), 7, uintptr(unsafe.Pointer(&device)), 0, uintptr(unsafe.Pointer(&ctx)))
	if int32(hr) < 0 {
		return fmt.Errorf("D3D11CreateDevice: %#x", hr)
	}
	if s.externalOutput {
		actual, err := deviceLUID(device)
		if err != nil || luid != 0 && actual != luid {
			ctx.release()
			device.release()
			if err != nil {
				return err
			}
			return fmt.Errorf("D3D11 returned LUID %#x instead of %#x", actual, luid)
		}
		s.luid = actual
	}
	s.device, s.ctx = device, ctx
	return nil
}

func (s *Surface) texture(w, h int) (texture, error) {
	// D3D11_TEXTURE2D_DESC: BGRA8, shader resource + render target, SHARED.
	desc := &[11]uint32{uint32(w), uint32(h), 1, 1, 87, 1, 0, 0, 0x28, 0, 2}
	var t texture
	if hr := s.device.call(5, uintptr(unsafe.Pointer(desc)), 0, uintptr(unsafe.Pointer(&t.obj))); int32(hr) < 0 {
		return texture{}, fmt.Errorf("CreateTexture2D: %#x", hr)
	}
	iid := syscall.GUID{Data1: 0x035f3ab4, Data2: 0x482e, Data3: 0x4e50, Data4: [8]byte{0xb4, 0x1f, 0x8a, 0x7f, 0x8b, 0xd8, 0x96, 0x0b}}
	var resource *object
	if hr := t.obj.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&resource))); int32(hr) < 0 {
		t.obj.release()
		return texture{}, fmt.Errorf("IDXGIResource: %#x", hr)
	}
	defer resource.release()
	if hr := resource.call(8, uintptr(unsafe.Pointer(&t.handle))); int32(hr) < 0 {
		t.obj.release()
		return texture{}, fmt.Errorf("GetSharedHandle: %#x", hr)
	}
	return t, nil
}

// Read copies into the public texture on demand. Serialize with Draw and Close.
func (s *Surface) Read() uintptr {
	s.ctx.call(47, uintptr(unsafe.Pointer(s.public.obj)), uintptr(unsafe.Pointer(s.internal.obj)))
	s.ctx.call(111)
	return s.public.handle
}
