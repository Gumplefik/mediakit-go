package videoout

import (
	"sync"
	"sync/atomic"

	"github.com/Gumplefik/mediakit-go/internal/angle"
)

// WindowsFrame is a read-only lease. Release it after the last use. It
// survives resize, fallback and Output.Close. Do not close Handle yourself.
// Open Handle with ID3D11Device1.OpenSharedResource1 and acquire/release
// IDXGIKeyedMutex key 0 around GPU reads. Software frames have Handle == 0
// and tightly packed opaque BGRA bytes. ID identifies the backing storage,
// not the OS handle (which Windows may reuse).
type WindowsFrame struct {
	// Retired closes when this texture leaves the pool. Consumers may
	// evict cached views after issuing pending draws. Leases stay valid.
	Retired       <-chan struct{}
	ID            uint64
	AdapterLUID   uint64 // zero for software frames
	Width, Height int
	Handle        uintptr
	BGRA          []byte
	storage       *slot
	release       func()
}

// Release returns the frame to the pool. Repeated calls are harmless.
func (f *WindowsFrame) Release() {
	if f != nil && f.release != nil {
		f.release()
	}
}

var nextStorageID atomic.Uint64

type slot struct {
	retired chan struct{}
	refs    atomic.Int32 // pool + published frame + outstanding leases
	id      uint64
	luid    uint64
	w, h    int
	gpu     *angle.Shared
	data    []byte
	record  func(uint64, bool, error)
}

func (s *slot) drop() {
	if s.refs.Add(-1) == 0 && s.gpu != nil {
		err := s.gpu.Close()
		if s.record != nil {
			s.record(s.id, false, err)
		}
	}
}

type frames struct {
	pending *gpuRequest
	mu      sync.Mutex
	latest  *slot
	n       uint64
}

func newFrames(*natives) *frames { return new(frames) }

func (f *frames) publish(s *slot) {
	f.mu.Lock()
	old := f.latest
	f.latest = s
	if s != nil {
		s.refs.Add(1)
		f.n++
	}
	f.mu.Unlock()
	if old != nil {
		old.drop()
	}
}

func (f *frames) clear() { f.publish(nil) }

func (f *frames) size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest == nil {
		return 0, 0
	}
	return f.latest.w, f.latest.h
}

func (f *frames) count() uint64 { f.mu.Lock(); defer f.mu.Unlock(); return f.n }

// AcquireFrame returns nil before the first publication and after Close.
func (o *Output) AcquireFrame() *WindowsFrame {
	f := o.frames
	f.mu.Lock()
	s := f.latest
	if s != nil {
		s.refs.Add(1)
	}
	f.mu.Unlock()
	if s == nil {
		return nil
	}
	out := &WindowsFrame{storage: s, Retired: s.retired, ID: s.id, AdapterLUID: s.luid, Width: s.w, Height: s.h, BGRA: s.data, release: sync.OnceFunc(s.drop)}
	if s.gpu != nil {
		out.Handle = s.gpu.Handle()
	}
	return out
}

// CopyPixelBuffer is macOS-only. Windows hosts use AcquireFrame.
func (o *Output) CopyPixelBuffer() uintptr { return 0 }

// Retain creates another independent lease. Call while the original is
// still leased, before Release. The caller must Release both leases.
func (f *WindowsFrame) Retain() *WindowsFrame {
	s := f.storage
	s.refs.Add(1)
	copy := *f
	copy.release = sync.OnceFunc(s.drop)
	return &copy
}
