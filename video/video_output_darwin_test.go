package video

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// voEvent is one host callback: Register, Unregister, TextureFrameAvailable
// or Resize.
type voEvent struct {
	kind   string
	handle int64
	id     int64
	w, h   float64
	thread uintptr
}

func (e voEvent) String() string {
	if e.kind == "Resize" {
		return fmt.Sprintf("Resize(%d, %d, %vx%v)", e.handle, e.id, e.w, e.h)
	}
	return fmt.Sprintf("%s(%d)", e.kind, e.id)
}

// recordingRegistry is a TextureRegistry plus ResizeFunc that records every
// call with its thread.
type recordingRegistry struct {
	mu       sync.Mutex
	nextID   int64
	textures map[int64]Texture
	events   []voEvent
	changed  chan struct{}
}

func newRecordingRegistry() *recordingRegistry {
	return &recordingRegistry{nextID: 41, textures: map[int64]Texture{}, changed: make(chan struct{}, 1)}
}

func (r *recordingRegistry) add(e voEvent) {
	e.thread = testutil.ThreadID()
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *recordingRegistry) Register(t Texture) int64 {
	r.mu.Lock()
	r.nextID++
	id := r.nextID
	r.textures[id] = t
	r.mu.Unlock()
	r.add(voEvent{kind: "Register", id: id})
	return id
}

func (r *recordingRegistry) Unregister(id int64) {
	r.add(voEvent{kind: "Unregister", id: id})
}

func (r *recordingRegistry) TextureFrameAvailable(id int64) {
	r.add(voEvent{kind: "TextureFrameAvailable", id: id})
}

func (r *recordingRegistry) onResize(handle, id int64, width, height float64) {
	r.add(voEvent{kind: "Resize", handle: handle, id: id, w: width, h: height})
}

func (r *recordingRegistry) snapshot() []voEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]voEvent(nil), r.events...)
}

func (r *recordingRegistry) texture(id int64) Texture {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.textures[id]
}

// waitFor waits until cond holds for the events from index from on, and
// returns the index just past the event where it first held.
func (r *recordingRegistry) waitFor(t *testing.T, from int, what string, cond func(e voEvent) bool) int {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		events := r.snapshot()
		for i := from; i < len(events); i++ {
			if cond(events[i]) {
				return i + 1
			}
		}
		select {
		case <-r.changed:
		case <-deadline:
			t.Fatalf("timed out waiting for %s; events: %v", what, events[from:])
		}
	}
}

// pixelBufferSize copies the registered texture's pixel buffer and returns
// its size.
func pixelBufferSize(t *testing.T, tex Texture) (w, h uint) {
	t.Helper()
	pb := tex.CopyPixelBuffer()
	if pb == 0 {
		t.Fatal("CopyPixelBuffer = 0 after a frame")
	}
	defer cf.Release(pb)
	return cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
}

// playingTestHandle is hwTestHandle with rgb.mp4 loaded, looping and playing.
func playingTestHandle(t *testing.T, h libmpv.Handle) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	video := filepath.Join(filepath.Dir(file), "..", "testdata", "rgb.mp4")
	if c := h.SetPropertyStringRaw("loop-file", "inf"); c != 0 {
		t.Fatalf("set loop-file = %d", c)
	}
	if err := h.Command("loadfile", video); err != nil {
		t.Fatal(err)
	}
	if c := h.SetPropertyStringRaw("pause", "no"); c != 0 {
		t.Fatalf("set pause = %d", c)
	}
}

func TestVideoOutputManager(t *testing.T) {
	for _, hw := range []bool{true, false} {
		name := "SW"
		if hw {
			name = "HW"
		}
		t.Run(name, func(t *testing.T) { testVideoOutputManager(t, hw) })
	}
}

func testVideoOutputManager(t *testing.T, hw bool) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	var mainThread uintptr
	main.Sync(func() { mainThread = testutil.ThreadID() })

	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, reg.onResize)
	handle := int64(h)

	var vo *VideoOutput
	main.Sync(func() {
		m.Create(handle, VideoOutputConfiguration{EnableHardwareAcceleration: hw})
		vo = m.videoOutputs[handle]
	})

	// Register, then the first textureUpdateCallback(id, 0x0).
	n := reg.waitFor(t, 0, "Resize(0x0)", func(e voEvent) bool { return e.kind == "Resize" })
	events := reg.snapshot()
	if len(events) != 2 || events[0].kind != "Register" {
		t.Fatalf("events after create = %v, want [Register Resize]", events)
	}
	id := events[0].id
	if e := events[1]; e.handle != handle || e.id != id || e.w != 0 || e.h != 0 {
		t.Fatalf("first resize = %v, want Resize(%d, %d, 0x0)", e, handle, id)
	}
	tex := reg.texture(id)
	if _, ok := tex.(*SafeResizableTexture); !ok {
		t.Fatalf("registered texture is %T, want *SafeResizableTexture", tex)
	}
	var workerThread uintptr
	testutil.OnWorker(vo.worker, func() { workerThread = testutil.ThreadID() })
	if workerThread == mainThread {
		t.Fatal("worker runs on main")
	}

	playingTestHandle(t, h)

	// The video size (64x48) from video-out-params, then frames.
	n = reg.waitFor(t, n, "Resize(64x48)", func(e voEvent) bool { return e.kind == "Resize" })
	if e := reg.snapshot()[n-1]; e.handle != handle || e.id != id || e.w != 64 || e.h != 48 {
		t.Fatalf("resize = %v, want Resize(%d, %d, 64x48)", e, handle, id)
	}
	for range 3 {
		n = reg.waitFor(t, n, "TextureFrameAvailable", func(e voEvent) bool { return e.kind == "TextureFrameAvailable" })
	}
	if w, ht := pixelBufferSize(t, tex); w != 64 || ht != 48 {
		t.Fatalf("pixel buffer = %dx%d, want 64x48", w, ht)
	}

	// SetSize: the next frame has the new size and the same id.
	w96, h64 := int64(96), int64(64)
	main.Sync(func() { m.SetSize(handle, &w96, &h64) })
	n = reg.waitFor(t, n, "Resize(96x64)", func(e voEvent) bool { return e.kind == "Resize" })
	if e := reg.snapshot()[n-1]; e.handle != handle || e.id != id || e.w != 96 || e.h != 64 {
		t.Fatalf("resize = %v, want Resize(%d, %d, 96x64)", e, handle, id)
	}
	n = reg.waitFor(t, n, "TextureFrameAvailable after SetSize", func(e voEvent) bool { return e.kind == "TextureFrameAvailable" })
	if w, ht := pixelBufferSize(t, tex); w != 96 || ht != 64 {
		t.Fatalf("pixel buffer = %dx%d, want 96x64", w, ht)
	}

	// Dispose: Unregister(id) on main, then nothing more for id.
	main.Sync(func() { m.Dispose(handle) })
	if _, ok := m.videoOutputs[handle]; ok {
		t.Fatal("video output still in the map after Dispose")
	}
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("texture not closed within 10s of Dispose")
	}
	time.Sleep(200 * time.Millisecond) // let any late callback show up
	events = reg.snapshot()

	unregistered := -1
	for i, e := range events {
		if e.thread != mainThread {
			t.Errorf("%v ran on thread %#x, want main %#x", e, e.thread, mainThread)
		}
		if e.kind == "TextureFrameAvailable" && e.id != id {
			t.Errorf("%v: id %d, want %d", e, e.id, id)
		}
		if e.kind == "Unregister" {
			if unregistered >= 0 || e.id != id {
				t.Errorf("unexpected %v", e)
			}
			unregistered = i
		}
	}
	if unregistered < 0 {
		t.Fatalf("no Unregister(%d); events: %v", id, events)
	}
	if after := events[unregistered+1:]; len(after) != 0 {
		t.Errorf("events after Unregister: %v", after)
	}
	t.Logf("%d host callbacks", len(events))

	// The texture is closed, so terminating mpv does not abort.
	h.TerminateDestroy()
}

// SetSize and Dispose on an unknown handle do nothing.
func TestVideoOutputManagerUnknownHandle(t *testing.T) {
	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, reg.onResize)
	w := int64(1)
	main.Sync(func() {
		m.SetSize(7, &w, &w)
		m.Dispose(7)
	})
	if e := reg.snapshot(); len(e) != 0 {
		t.Fatalf("events = %v, want none", e)
	}
}

// The deinit waits for the last job, as ARC does: Dispose while a job runs
// releases the map's reference only, and the teardown happens when the job
// ends. Afterwards the texture's [weak self] update callback does nothing.
func TestVideoOutputDisposeWaitsForJob(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	m := NewVideoOutputManager(reg, main, reg.onResize)
	handle := int64(h)

	var vo *VideoOutput
	main.Sync(func() {
		m.Create(handle, VideoOutputConfiguration{EnableHardwareAcceleration: false})
		vo = m.videoOutputs[handle]
	})
	reg.waitFor(t, 0, "Resize(0x0)", func(e voEvent) bool { return e.kind == "Resize" })

	// A running job, which holds self strongly as upstream's closures do.
	running, block := make(chan struct{}), make(chan struct{})
	vo.retain()
	vo.worker.Enqueue(func() {
		defer vo.release()
		close(running)
		<-block
	})
	<-running

	main.Sync(func() { m.Dispose(handle) })
	main.Sync(func() {})
	for _, e := range reg.snapshot() {
		if e.kind == "Unregister" {
			t.Fatal("Unregister while a job still holds the video output")
		}
	}
	select {
	case <-vo.closed:
		t.Fatal("texture closed while a job still holds the video output")
	default:
	}
	if !vo.tryRetain() {
		t.Fatal("weak load failed while a job holds the video output")
	}
	vo.release()

	close(block)
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("texture not closed within 10s of the job's end")
	}
	n := len(reg.snapshot())
	if e := reg.snapshot()[n-1]; e.kind != "Unregister" || e.id != reg.snapshot()[0].id {
		t.Fatalf("last event = %v, want Unregister(%d)", e, reg.snapshot()[0].id)
	}

	main.Sync(vo.weakUpdateCallback)
	if c := vo.ref.Count(); c != 0 {
		t.Fatalf("count after the deinit and a weak callback = %d, want 0", c)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(reg.snapshot()); got != n {
		t.Fatalf("events after the deinit: %v", reg.snapshot()[n:])
	}
	h.TerminateDestroy()
}

// A caller outside the package drives a VideoOutput through its exported API
// only: NewVideoOutput, SetSize, Release. Release reaches the deinit, the
// Unregister and the texture close.
func TestVideoOutputExportedLifecycle(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()
	reg := newRecordingRegistry()
	handle := int64(h)

	vo := NewVideoOutput(handle, VideoOutputConfiguration{EnableHardwareAcceleration: false}, reg, main, reg.onResize)
	n := reg.waitFor(t, 0, "Resize(0x0)", func(e voEvent) bool { return e.kind == "Resize" })
	id := reg.snapshot()[0].id

	w, ht := int64(96), int64(64)
	vo.SetSize(&w, &ht)
	w = 128 // the queued request must still use the submitted width
	playingTestHandle(t, h)
	n = reg.waitFor(t, n, "Resize(96x64)", func(e voEvent) bool { return e.kind == "Resize" })
	if e := reg.snapshot()[n-1]; e.id != id || e.w != 96 || e.h != 64 {
		t.Fatalf("resize = %v, want Resize(%d, %d, 96x64)", e, handle, id)
	}
	reg.waitFor(t, n, "TextureFrameAvailable", func(e voEvent) bool { return e.kind == "TextureFrameAvailable" })

	main.Sync(vo.Release)
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("texture not closed within 10s of Release")
	}
	reg.waitFor(t, 0, "Unregister", func(e voEvent) bool { return e.kind == "Unregister" && e.id == id })
	h.TerminateDestroy()
}

// A non-terminating exit handler leaves a failed output without a texture.
// The render context already on the handle makes
// mpv_render_context_create in TextureHW.initMPV fail.
func TestVideoOutputReleaseAfterExitInInit(t *testing.T) {
	h := testutil.HWTestHandle(t)
	main := NewSerialQueue()
	defer main.Close()

	w := NewWorker()
	var first *TextureHW
	testutil.OnWorker(w, func() { first = NewTextureHW(int64(h), func() {}, main) })

	exited := make(chan int, 1)
	SetExitHandler(func(code int) {
		exited <- code
		runtime.Goexit()
	})
	t.Cleanup(func() { SetExitHandler(nil) })

	reg := newRecordingRegistry()
	vo := NewVideoOutput(int64(h), VideoOutputConfiguration{EnableHardwareAcceleration: true}, reg, main, reg.onResize)
	select {
	case code := <-exited:
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("exit handler not called within 10s")
	}
	if err := vo.waitUntilInitialized(); err == nil {
		t.Fatal("initialization succeeded with an occupied render context")
	}
	if vo.closeTexture != nil {
		t.Fatal("closeTexture assigned although _init ended in the exit handler")
	}

	main.Sync(vo.Release)
	select {
	case <-vo.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("teardown not done within 10s of Release")
	}
	if e := reg.snapshot(); len(e) != 1 || e[0].kind != "Unregister" || e[0].id != -1 {
		t.Fatalf("events = %v, want [Unregister(-1)]", e)
	}

	testutil.OnWorker(w, first.Close)
	w.Cancel()
	w.Wait()
	h.TerminateDestroy()
}
