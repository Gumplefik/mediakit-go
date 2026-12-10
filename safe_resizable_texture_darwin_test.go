package mediakit

import (
	"sync"
	"sync/atomic"
	"testing"
)

type fakeTexture struct {
	active   atomic.Int32
	overlap  atomic.Bool
	resizes  atomic.Int32
	renders  atomic.Int32
	lastSize Size
	copies   atomic.Int32
}

func (f *fakeTexture) enter() {
	if f.active.Add(1) != 1 {
		f.overlap.Store(true)
	}
}
func (f *fakeTexture) Resize(s Size) {
	f.enter()
	f.lastSize = s
	f.resizes.Add(1)
	f.active.Add(-1)
}
func (f *fakeTexture) Render(s Size) {
	f.enter()
	f.lastSize = s
	f.renders.Add(1)
	f.active.Add(-1)
}
func (f *fakeTexture) CopyPixelBuffer() uintptr { f.copies.Add(1); return 42 }

func TestSafeResizableTextureSerializes(t *testing.T) {
	f := &fakeTexture{}
	s := NewSafeResizableTexture(f)
	var _ ResizableTexture = s
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				s.Resize(Size{1, 2})
				s.Render(Size{3, 4})
			}
		}()
	}
	wg.Wait()
	if f.overlap.Load() {
		t.Fatal("resize/render overlapped")
	}
	if f.resizes.Load() != 4000 || f.renders.Load() != 4000 {
		t.Fatalf("resizes=%d renders=%d", f.resizes.Load(), f.renders.Load())
	}
}

func TestSafeResizableTextureCopyUnlocked(t *testing.T) {
	f := &fakeTexture{}
	s := NewSafeResizableTexture(f)
	s.mu.Lock() // a held lock must not block CopyPixelBuffer
	defer s.mu.Unlock()
	if s.CopyPixelBuffer() != 42 || f.copies.Load() != 1 {
		t.Fatal("copy not forwarded")
	}
}
