package angle

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Adapter identifies a hardware DXGI adapter for this Windows boot.
type Adapter struct {
	Name string
	LUID uint64
}

// DXGI_ADAPTER_DESC1. The final flag distinguishes software adapters.
type adapterDesc struct {
	name   [128]uint16
	ids    [4]uint32
	memory [3]uintptr
	luid   uint64
	flags  uint32
}

func Adapters() ([]Adapter, error) {
	list, _, err := enumerate(0)
	return list, err
}

// enumerate uses DXGI 1.1. A nonzero wanted LUID transfers one COM reference
// to the caller. A legacy DXGI 1.0 factory can break OpenSharedResource1.
func enumerate(wanted uint64) ([]Adapter, *object, error) {
	proc := syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	if err := proc.Find(); err != nil {
		return nil, nil, err
	}
	iid := syscall.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *object
	hr, _, _ := proc.Call(uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 {
		return nil, nil, fmt.Errorf("CreateDXGIFactory1: %#x", hr)
	}
	defer factory.release()
	var list []Adapter
	for i := uintptr(0); ; i++ {
		var a *object
		hr := uint32(factory.call(12, i, uintptr(unsafe.Pointer(&a))))
		if hr == 0x887a0002 {
			break
		} // DXGI_ERROR_NOT_FOUND
		if int32(hr) < 0 {
			return nil, nil, fmt.Errorf("EnumAdapters1: %#x", hr)
		}
		var desc adapterDesc
		if hr := a.call(10, uintptr(unsafe.Pointer(&desc))); int32(hr) < 0 {
			a.release()
			return nil, nil, fmt.Errorf("GetDesc1: %#x", hr)
		}
		if desc.flags&2 == 0 {
			if wanted != 0 && desc.luid == wanted {
				return nil, a, nil
			}
			list = append(list, Adapter{syscall.UTF16ToString(desc.name[:]), desc.luid})
		}
		a.release()
	}
	if wanted != 0 {
		return nil, nil, fmt.Errorf("no hardware DXGI adapter for LUID %#x", wanted)
	}
	return list, nil, nil
}

func deviceLUID(device *object) (uint64, error) {
	iid := syscall.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	var dx, a *object
	if hr := device.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dx))); int32(hr) < 0 {
		return 0, fmt.Errorf("IDXGIDevice: %#x", hr)
	}
	defer dx.release()
	if hr := dx.call(7, uintptr(unsafe.Pointer(&a))); int32(hr) < 0 {
		return 0, fmt.Errorf("GetAdapter: %#x", hr)
	}
	defer a.release()
	var desc adapterDesc
	if hr := a.call(8, uintptr(unsafe.Pointer(&desc))); int32(hr) < 0 {
		return 0, fmt.Errorf("GetDesc: %#x", hr)
	}
	return desc.luid, nil
}

// WithAdapter borrows an IDXGIAdapter1 for creating an independent consumer.
func WithAdapter(luid uint64, use func(unsafe.Pointer) error) error {
	if luid == 0 {
		return use(nil)
	}
	_, a, err := enumerate(luid)
	if err != nil {
		return err
	}
	defer a.release()
	return use(unsafe.Pointer(a))
}
