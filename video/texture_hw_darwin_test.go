package video

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// hwTestHandle makes an initialized mpv handle for the HW render path. The
// caller destroys it.
func hwTestHandle(t *testing.T) libmpv.Handle {
	t.Helper()
	if err := libmpv.Load(); err != nil {
		t.Skipf("libmpv not installed: %v", err)
	}
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"vo", "libmpv"}, {"vid", "auto"}, {"hwdec", "auto"},
		{"pause", "yes"}, {"keep-open", "yes"}, {"ao", "null"}, {"terminal", "no"},
	} {
		if c := h.SetOptionStringRaw(kv[0], kv[1]); c != 0 {
			h.TerminateDestroy()
			t.Fatalf("set option %s = %d", kv[0], c)
		}
	}
	if err := h.Initialize(); err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	return h
}

// onWorker runs f on w and waits for it.
func onWorker(w *Worker, f func()) {
	done := make(chan struct{})
	w.Enqueue(func() {
		defer close(done)
		f()
	})
	<-done
}

// centrePixel locks pb read-only and returns its centre BGRA pixel and size.
func centrePixel(t *testing.T, pb uintptr) (px [4]byte, w, h uint) {
	t.Helper()
	const readOnly = 1 // kCVPixelBufferLock_ReadOnly
	if c := cv.PixelBufferLockBaseAddress(pb, readOnly); c != 0 {
		t.Fatalf("CVPixelBufferLockBaseAddress = %d", c)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	w, h = cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
	stride := cv.PixelBufferGetBytesPerRow(pb)
	base := cv.PixelBufferGetBaseAddress(pb)
	p := unsafe.Slice((*byte)(base), stride*h)[(h/2)*stride+(w/2)*4:][:4]
	copy(px[:], p)
	return px, w, h
}

func TestTextureHW(t *testing.T) {
	h := hwTestHandle(t)
	_, file, _, _ := runtime.Caller(0)
	video := filepath.Join(filepath.Dir(file), "..", "testdata", "rgb.mp4")

	main := NewSerialQueue()
	defer main.Close()
	var mainThread uintptr
	main.Sync(func() { mainThread = testThreadID() })

	w := NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	updates := make(chan uintptr, 1024)
	var tex *TextureHW
	onWorker(w, func() {
		tex = NewTextureHW(int64(h), func() { updates <- testThreadID() }, main)
	})

	size := Size{Width: 64, Height: 48}
	onWorker(w, func() { tex.Resize(size) })
	if n := len(tex.textureContexts.owned()); n != 3 {
		t.Fatalf("contexts after resize = %d, want 3", n)
	}
	if pb := tex.CopyPixelBuffer(); pb != 0 {
		t.Fatalf("CopyPixelBuffer before render = %#x, want 0", pb)
	}

	if err := h.Command("loadfile", video); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(5 * time.Second)
	renders := 0
	for red := false; !red; {
		select {
		case thread := <-updates:
			if thread != mainThread {
				t.Fatalf("update callback ran on thread %#x, want main %#x", thread, mainThread)
			}
		case <-deadline:
			t.Fatalf("no red frame within 5s (%d renders)", renders)
		}
		onWorker(w, func() { tex.Render(size) })
		renders++
		pb := tex.CopyPixelBuffer()
		if pb == 0 {
			t.Fatal("CopyPixelBuffer after render = 0")
		}
		px, pw, ph := centrePixel(t, pb)
		cf.Release(pb)
		if pw != 64 || ph != 48 {
			t.Fatalf("pixel buffer size = %dx%d, want 64x48", pw, ph)
		}
		t.Logf("render %d: centre BGRA = %v", renders, px)
		red = px[2] > 200 && px[1] < 60 && px[0] < 60
	}

	onWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

// CopyPixelBuffer on a consumer goroutine races with Resize and Render on the
// worker; the consumer's reference keeps the context alive, as ARC does.
func TestTextureHWCopyPixelBufferDuringResize(t *testing.T) {
	h := hwTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	w := NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	var tex *TextureHW
	onWorker(w, func() { tex = NewTextureHW(int64(h), func() {}, main) })

	stop := make(chan struct{})
	copied := make(chan int)
	go func() {
		n := 0
		for {
			select {
			case <-stop:
				copied <- n
				return
			default:
			}
			if pb := tex.CopyPixelBuffer(); pb != 0 {
				if cv.PixelBufferGetWidth(pb) == 0 {
					t.Error("copied pixel buffer has width 0")
				}
				cf.Release(pb)
				n++
			}
		}
	}()
	for i := range 200 {
		size := Size{Width: float64(32 + i%3*16), Height: 48}
		onWorker(w, func() {
			tex.Resize(size)
			tex.Render(size)
		})
	}
	close(stop)
	if n := <-copied; n == 0 {
		t.Error("no pixel buffers copied during 200 resizes")
	}

	onWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

// A context retained as CopyPixelBuffer does survives a Resize until that
// reference is released, and the deinit then runs on the releasing thread.
func TestTextureHWResizeKeepsRetainedContext(t *testing.T) {
	h := hwTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	w := NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	var tex *TextureHW
	onWorker(w, func() { tex = NewTextureHW(int64(h), func() {}, main) })
	size := Size{Width: 64, Height: 48}
	onWorker(w, func() {
		tex.Resize(size)
		tex.Render(size)
	})

	c, ok := tex.textureContexts.Current()
	if !ok {
		t.Fatal("no current context after render")
	}

	// CopyPixelBuffer keeps its reference after releasing the manager lock.
	held := 0
	t.Cleanup(func() { copyPixelBufferHeldHook = nil })
	copyPixelBufferHeldHook = func(_ *TextureHW, hc *TextureGLContext) {
		held++
		if hc != c {
			t.Error("CopyPixelBuffer held another context than current")
		}
		if n := hc.count.Load(); n != 2 {
			t.Errorf("context count inside CopyPixelBuffer = %d, want 2", n)
		}
	}
	cf.Release(tex.CopyPixelBuffer())
	copyPixelBufferHeldHook = nil
	if held != 1 {
		t.Fatalf("CopyPixelBuffer held the context %d times, want 1", held)
	}
	if n := c.count.Load(); n != 1 {
		t.Fatalf("context count after CopyPixelBuffer = %d, want 1", n)
	}

	c.retain() // an in-flight CopyPixelBuffer
	pb := cf.Retain(c.pixelBuffer)
	defer cf.Release(pb)
	base := cf.GetRetainCount(pb)

	onWorker(w, func() { tex.Resize(size) })
	if n := cf.GetRetainCount(pb); n != base {
		t.Errorf("after resize: pixel buffer retain count = %d, want %d (context deinit ran early)", n, base)
	}
	c.release()
	if n := cf.GetRetainCount(pb); n != base-1 {
		t.Errorf("after release: pixel buffer retain count = %d, want %d (context deinit did not run)", n, base-1)
	}

	onWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

func TestTextureHWCloseWaitsForCopyPixelBuffer(t *testing.T) {
	h := hwTestHandle(t)
	defer h.TerminateDestroy()
	main := NewSerialQueue()
	defer main.Close()
	w := NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	var tex *TextureHW
	onWorker(w, func() {
		tex = NewTextureHW(int64(h), func() {}, main)
		size := Size{Width: 64, Height: 48}
		tex.Resize(size)
		tex.Render(size)
	})

	held := make(chan struct{})
	resume := make(chan struct{})
	copyPixelBufferHeldHook = func(*TextureHW, *TextureGLContext) {
		close(held)
		<-resume
	}
	defer func() { copyPixelBufferHeldHook = nil }()
	copied := make(chan uintptr, 1)
	go func() { copied <- tex.CopyPixelBuffer() }()
	<-held

	closing := make(chan struct{})
	closed := make(chan struct{})
	w.Enqueue(func() {
		close(closing)
		tex.Close()
		close(closed)
	})
	<-closing
	select {
	case <-closed:
		t.Error("Close returned while CopyPixelBuffer still held the context")
	case <-time.After(150 * time.Millisecond):
	}
	close(resume)
	pb := <-copied
	if pb == 0 {
		t.Error("in-flight CopyPixelBuffer did not return its buffer")
	} else {
		cf.Release(pb)
	}
	<-closed
}
