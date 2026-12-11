package libmpv

import "fmt"

// Bindings added for layer 2 (videoout): a weak client of its own on the
// host's core, and its destruction.
var (
	mpvCreateWeakClient func(h uintptr, name string) uintptr
	mpvDestroy          func(h uintptr)
)

// CreateWeakClient is mpv_create_weak_client: a new handle on h's core with
// its own event queue. It does not keep the core alive: when the host
// destroys its last handle, the weak client receives EventShutdown and must
// then call Destroy.
func (h Handle) CreateWeakClient(name string) (Handle, error) {
	if err := Load(); err != nil {
		return 0, err
	}
	c := mpvCreateWeakClient(uintptr(h), name)
	if c == 0 {
		return 0, fmt.Errorf("mpv create weak client: failed")
	}
	return Handle(c), nil
}

// Destroy is mpv_destroy: it detaches and frees this handle only.
func (h Handle) Destroy() { mpvDestroy(uintptr(h)) }
