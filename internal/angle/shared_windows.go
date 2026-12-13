package angle

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// Shared is an NT-handle texture, distinct from the legacy EGL pbuffer.
// Both the producer and the device opening it use key 0.
type Shared struct {
	tex, mutex *object
	handle     syscall.Handle
}

func (t *Shared) Handle() uintptr { return uintptr(t.handle) }

func (t *Shared) Close() error {
	var err error
	if t.handle != 0 {
		err = syscall.CloseHandle(t.handle)
	}
	t.mutex.release()
	t.tex.release()
	*t = Shared{}
	return err
}

func (s *Surface) NewShared(w, h int) (*Shared, error) {
	// BGRA8, shader resource | render target, SHARED_NTHANDLE | SHARED_KEYEDMUTEX.
	desc := [11]uint32{uint32(w), uint32(h), 1, 1, 87, 1, 0, 0, 0x28, 0, 0x900}
	t := new(Shared)
	if hr := s.device.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&t.tex))); int32(hr) < 0 {
		return nil, fmt.Errorf("CreateTexture2D(NT): %#x", hr)
	}
	keyed := syscall.GUID{Data1: 0x9d8e1289, Data2: 0xd7b3, Data3: 0x465f, Data4: [8]byte{0x81, 0x26, 0x25, 0x0e, 0x34, 0x9a, 0xf8, 0x5d}}
	if hr := t.tex.call(0, uintptr(unsafe.Pointer(&keyed)), uintptr(unsafe.Pointer(&t.mutex))); int32(hr) < 0 {
		t.Close()
		return nil, fmt.Errorf("IDXGIKeyedMutex: %#x", hr)
	}
	iid := syscall.GUID{Data1: 0x30961379, Data2: 0x4609, Data3: 0x4a41, Data4: [8]byte{0x99, 0x8e, 0x54, 0xfe, 0x56, 0x7e, 0xe0, 0xc1}}
	var res *object
	if hr := t.tex.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&res))); int32(hr) < 0 {
		t.Close()
		return nil, fmt.Errorf("IDXGIResource1: %#x", hr)
	}
	defer res.release()
	if hr := res.call(13, 0, 0x80000001, 0, uintptr(unsafe.Pointer(&t.handle))); int32(hr) < 0 {
		t.Close()
		return nil, fmt.Errorf("CreateSharedHandle: %#x", hr)
	}
	return t, nil
}

var ErrBusy = errors.New("shared texture is in use")

// Publish finishes EGL writes and queues the copy under the keyed mutex.
// Never wait on the consumer: another slot or a later frame can be used.
func (s *Surface) Publish(t *Shared) error {
	// CopyResource and Flush have no HRESULT. A removed device must
	// enter normal failure handling rather than publish a stale frame.
	if hr := s.device.call(39); int32(hr) < 0 {
		return fmt.Errorf("GetDeviceRemovedReason: %#x", uint32(hr))
	}
	switch hr := uint32(t.mutex.call(8, 0, 0)); hr {
	case 0x102:
		return ErrBusy
	case 0:
	default:
		return fmt.Errorf("AcquireSync: %#x", hr)
	}
	egl.finish()
	s.ctx.call(47, uintptr(unsafe.Pointer(t.tex)), uintptr(unsafe.Pointer(s.internal.obj)))
	s.ctx.call(111)
	if hr := uint32(t.mutex.call(9, 0)); hr != 0 {
		return fmt.Errorf("ReleaseSync: %#x", hr)
	}
	return nil
}
