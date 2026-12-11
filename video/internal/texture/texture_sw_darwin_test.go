package texture

import (
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// newTestTextureSW makes a TextureSW on w and waits until main has run its
// initMPV.
func newTestTextureSW(t *testing.T, h int64, w *dispatch.Worker, main *dispatch.SerialQueue, updateCallback func()) *TextureSW {
	t.Helper()
	var tex *TextureSW
	testutil.OnWorker(w, func() { tex = NewTextureSW(h, updateCallback, main) })
	main.Sync(func() {})
	if tex.renderContext == 0 {
		t.Fatal("render context not created after main ran")
	}
	return tex
}

// The render context is created by a job the constructor schedules on main.
func TestTextureSWInitMPVOnMain(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := dispatch.NewSerialQueue()
	defer main.Close()
	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	// Hold main so that the constructor's job cannot run yet.
	release := make(chan struct{})
	main.Async(func() { <-release })

	var tex *TextureSW
	testutil.OnWorker(w, func() { tex = NewTextureSW(int64(h), func() {}, main) })
	if tex.renderContext != 0 {
		t.Fatal("render context created before main ran")
	}
	close(release)
	main.Sync(func() {})
	if tex.renderContext == 0 {
		t.Fatal("render context not created after main ran")
	}

	testutil.OnWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

func TestTextureSWCloseBeforeQueuedInit(t *testing.T) {
	h := testutil.HWTestHandle(t)
	defer h.TerminateDestroy()
	main := dispatch.NewSerialQueue()
	defer main.Close()

	var tex *TextureSW
	main.Sync(func() {
		tex = NewTextureSW(int64(h), func() {}, main)
		tex.Close()
	})
	main.Sync(func() {}) // let the queued initialization run

	replacement, err := h.NewSWRender()
	if err != nil {
		tex.Close() // clean up any leaked context before destroying the handle
		t.Fatalf("a texture closed before initialization still owns the mpv render context: %v", err)
	}
	replacement.Free()
	if tex.callbackID != 0 || tex.initialization.Wait() == nil {
		t.Fatal("closing the texture did not cancel queued initialization")
	}
}

// After load, render fills the buffer with the red first frame. The whole
// frame is checked, so a stride other than CVPixelBufferGetBytesPerRow would
// show; 60x45 (the video aspect, so no letterbox) pads rows past 4*60 bytes.
func TestTextureSW(t *testing.T) {
	for _, size := range []geom.Size{{Width: 64, Height: 48}, {Width: 60, Height: 45}} {
		t.Run(fmt.Sprintf("%vx%v", size.Width, size.Height), func(t *testing.T) {
			testTextureSWRedFrame(t, size)
		})
	}
}

func testTextureSWRedFrame(t *testing.T, size geom.Size) {
	h := testutil.HWTestHandle(t)
	video := testutil.TestdataPath("rgb.mp4")

	main := dispatch.NewSerialQueue()
	defer main.Close()
	var mainThread uintptr
	main.Sync(func() { mainThread = testutil.ThreadID() })

	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	updates := make(chan uintptr, 1024)
	tex := newTestTextureSW(t, int64(h), w, main, func() { updates <- testutil.ThreadID() })

	testutil.OnWorker(w, func() { tex.Resize(size) })
	if n := len(tex.textureContexts.owned()); n != 3 {
		t.Fatalf("contexts after resize = %d, want 3", n)
	}
	if pb := tex.CopyPixelBuffer(); pb != 0 {
		t.Fatalf("CopyPixelBuffer before render = %#x, want 0", pb)
	}

	if err := h.Command("loadfile", video); err != nil {
		t.Fatal(err)
	}

	isRed := func(px []byte) bool { return px[2] > 200 && px[1] < 60 && px[0] < 60 }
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
		testutil.OnWorker(w, func() { tex.Render(size) })
		renders++
		for _, c := range tex.textureContexts.owned() {
			if n := c.ref.Count(); n != 1 {
				t.Fatalf("context count after render = %d, want 1", n)
			}
		}
		pb := tex.CopyPixelBuffer()
		if pb == 0 {
			t.Fatal("CopyPixelBuffer after render = 0")
		}
		px, pw, ph := testutil.CentrePixel(t, pb)
		if pw != uint(size.Width) || ph != uint(size.Height) {
			cf.Release(pb)
			t.Fatalf("pixel buffer size = %dx%d, want %vx%v", pw, ph, size.Width, size.Height)
		}
		t.Logf("render %d: centre BGRA = %v", renders, px)
		red = isRed(px[:])
		if red {
			stride, notRed := wholeFrame(t, pb, isRed)
			t.Logf("bytes per row = %d, pixels not red = %d", stride, notRed)
			if notRed != 0 {
				t.Errorf("%d pixels not red in the red frame", notRed)
			}
		}
		cf.Release(pb)
	}

	testutil.OnWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

// wholeFrame locks pb read-only and counts the pixels for which ok is false,
// reading rows CVPixelBufferGetBytesPerRow apart.
func wholeFrame(t *testing.T, pb uintptr, ok func(px []byte) bool) (stride uint, bad int) {
	t.Helper()
	const readOnly = 1 // kCVPixelBufferLock_ReadOnly
	if c := cv.PixelBufferLockBaseAddress(pb, readOnly); c != 0 {
		t.Fatalf("CVPixelBufferLockBaseAddress = %d", c)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	w, h := cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
	stride = cv.PixelBufferGetBytesPerRow(pb)
	mem := unsafe.Slice((*byte)(cv.PixelBufferGetBaseAddress(pb)), stride*h)
	for y := range h {
		for x := range w {
			if !ok(mem[y*stride+x*4:][:4]) {
				bad++
			}
		}
	}
	return stride, bad
}

// CopyPixelBuffer on a consumer goroutine races with Resize and Render on the
// worker; the consumer's reference keeps the context alive, as ARC does.
func TestTextureSWCopyPixelBufferDuringResize(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := dispatch.NewSerialQueue()
	defer main.Close()
	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	tex := newTestTextureSW(t, int64(h), w, main, func() {})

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
		size := geom.Size{Width: float64(32 + i%3*16), Height: 48}
		testutil.OnWorker(w, func() {
			tex.Resize(size)
			tex.Render(size)
		})
	}
	close(stop)
	if n := <-copied; n == 0 {
		t.Error("no pixel buffers copied during 200 resizes")
	}

	testutil.OnWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}

// A context retained as CopyPixelBuffer does survives a Resize until that
// reference is released, and the deinit then runs on the releasing thread.
func TestTextureSWResizeKeepsRetainedContext(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := dispatch.NewSerialQueue()
	defer main.Close()
	w := dispatch.NewWorker()
	defer func() {
		w.Cancel()
		w.Wait()
	}()

	tex := newTestTextureSW(t, int64(h), w, main, func() {})
	size := geom.Size{Width: 64, Height: 48}
	testutil.OnWorker(w, func() {
		tex.Resize(size)
		tex.Render(size)
	})

	c, ok := tex.textureContexts.Current()
	if !ok {
		t.Fatal("no current context after render")
	}

	// CopyPixelBuffer takes its reference with the manager lock held.
	held := 0
	t.Cleanup(func() { textureSWCopyPixelBufferHeldHook = nil })
	textureSWCopyPixelBufferHeldHook = func(_ *TextureSW, hc *TextureSWContext) {
		held++
		if hc != c {
			t.Error("CopyPixelBuffer held another context than current")
		}
		if n := hc.ref.Count(); n != 2 {
			t.Errorf("context count inside CopyPixelBuffer = %d, want 2", n)
		}
		if tex.textureContexts.mu.TryLock() {
			tex.textureContexts.mu.Unlock()
			t.Error("CopyPixelBuffer retained the context without the manager lock held")
		}
	}
	cf.Release(tex.CopyPixelBuffer())
	textureSWCopyPixelBufferHeldHook = nil
	if held != 1 {
		t.Fatalf("CopyPixelBuffer held the context %d times, want 1", held)
	}
	if n := c.ref.Count(); n != 1 {
		t.Fatalf("context count after CopyPixelBuffer = %d, want 1", n)
	}

	c.retain() // an in-flight CopyPixelBuffer
	pb := cf.Retain(c.pixelBuffer)
	defer cf.Release(pb)
	base := cf.GetRetainCount(pb)

	testutil.OnWorker(w, func() { tex.Resize(size) })
	if n := cf.GetRetainCount(pb); n != base {
		t.Errorf("after resize: pixel buffer retain count = %d, want %d (context deinit ran early)", n, base)
	}
	c.release()
	if n := cf.GetRetainCount(pb); n != base-1 {
		t.Errorf("after release: pixel buffer retain count = %d, want %d (context deinit did not run)", n, base-1)
	}

	testutil.OnWorker(w, func() { tex.Close() })
	h.TerminateDestroy()
}
