package testutil

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/angle"
)

// The test consumer owns a separate D3D11 device, like Flutter's rasterizer.
// Readback is only for assertions. Production frames stay on the GPU.
type testCOM struct{ table *[49]uintptr }

//go:uintptrescapes
func (p *testCOM) call(slot int, args ...uintptr) int32 {
	v, _, _ := syscall.SyscallN(p.table[slot], append([]uintptr{uintptr(unsafe.Pointer(p))}, args...)...)
	return int32(v)
}

type D3DReader struct {
	LUID        uint64
	device, ctx *testCOM
}

func (d *D3DReader) Close() {
	if d.ctx != nil {
		d.ctx.call(2)
	}
	if d.device != nil {
		d.device.call(2)
	}
}

func (d *D3DReader) Center(handle uintptr, w, h int, nt bool) ([3]byte, error) {
	return d.Pixel(handle, w, h, nt, w/2, h/2)
}

func (d *D3DReader) Pixel(handle uintptr, w, h int, nt bool, x, y int) ([3]byte, error) {
	var rgb [3]byte
	if x < 0 || x >= w || y < 0 || y >= h {
		return rgb, fmt.Errorf("out-of-bounds pixel %d,%d", x, y)
	}
	if d.device == nil {
		err := angle.WithAdapter(d.LUID, func(adapter unsafe.Pointer) error {
			driver := uintptr(1)
			if adapter != nil {
				driver = 0
			}
			proc := syscall.NewLazyDLL("d3d11.dll").NewProc("D3D11CreateDevice")
			if err := proc.Find(); err != nil {
				return err
			}
			hr, _, _ := proc.Call(uintptr(adapter), driver, 0, 0, 0, 0, 7, uintptr(unsafe.Pointer(&d.device)), 0, uintptr(unsafe.Pointer(&d.ctx)))
			if int32(hr) < 0 {
				return fmt.Errorf("consumer device: %#x", hr)
			}
			return nil
		})
		if err != nil {
			return rgb, err
		}
	}
	iid := syscall.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	var shared, staging *testCOM
	device, slot := d.device, 28
	if nt {
		iid1 := syscall.GUID{Data1: 0xa04bfb29, Data2: 0x08ef, Data3: 0x43d6, Data4: [8]byte{0xa4, 0x9c, 0xa9, 0xbd, 0xbd, 0xcb, 0xe6, 0x86}}
		var d1 *testCOM
		if hr := device.call(0, uintptr(unsafe.Pointer(&iid1)), uintptr(unsafe.Pointer(&d1))); hr < 0 {
			return rgb, fmt.Errorf("ID3D11Device1: %#x", hr)
		}
		defer d1.call(2)
		device, slot = d1, 48
	}
	if hr := device.call(slot, handle, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&shared))); hr < 0 {
		return rgb, fmt.Errorf("OpenSharedResource: %#x", hr)
	}
	defer shared.call(2)
	if nt {
		keyed := syscall.GUID{Data1: 0x9d8e1289, Data2: 0xd7b3, Data3: 0x465f, Data4: [8]byte{0x81, 0x26, 0x25, 0x0e, 0x34, 0x9a, 0xf8, 0x5d}}
		var mutex *testCOM
		if hr := shared.call(0, uintptr(unsafe.Pointer(&keyed)), uintptr(unsafe.Pointer(&mutex))); hr < 0 {
			return rgb, fmt.Errorf("keyed mutex: %#x", hr)
		}
		defer mutex.call(2)
		if hr := mutex.call(8, 0, 100); hr != 0 {
			return rgb, fmt.Errorf("acquire: %#x", hr)
		}
		defer mutex.call(9, 0)
	}
	var desc [11]uint32
	shared.call(10, uintptr(unsafe.Pointer(&desc)))
	if int(desc[0]) != w || int(desc[1]) != h || desc[4] != 87 {
		return rgb, fmt.Errorf("unexpected BGRA texture: %v", desc)
	}
	desc[7], desc[8], desc[9], desc[10] = 3, 0, 0x20000, 0
	if hr := d.device.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&staging))); hr < 0 {
		return rgb, fmt.Errorf("staging: %#x", hr)
	}
	defer staging.call(2)
	d.ctx.call(47, uintptr(unsafe.Pointer(staging)), uintptr(unsafe.Pointer(shared)))
	var mapped struct {
		data         unsafe.Pointer
		pitch, depth uint32
	}
	if hr := d.ctx.call(14, uintptr(unsafe.Pointer(staging)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped))); hr < 0 {
		return rgb, fmt.Errorf("Map: %#x", hr)
	}
	defer d.ctx.call(15, uintptr(unsafe.Pointer(staging)), 0)
	bgra := (*[4]byte)(unsafe.Add(mapped.data, int(mapped.pitch)*y+4*x))
	return [3]byte{bgra[2], bgra[1], bgra[0]}, nil
}
