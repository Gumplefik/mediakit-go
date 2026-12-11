package video

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/dispatch"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// callLog records property sets and manager calls in order.
type callLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *callLog) add(format string, args ...any) {
	l.mu.Lock()
	l.calls = append(l.calls, fmt.Sprintf(format, args...))
	l.mu.Unlock()
}

func (l *callLog) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.calls
	l.calls = nil
	return c
}

func ptrString(v *int64) string {
	if v == nil {
		return "nil"
	}
	return fmt.Sprint(*v)
}

// fakeManager is a videoOutputManager that records its calls. Its Create
// answers with the first resize (id 42, 0x0) on main, as VideoOutput does.
type fakeManager struct {
	main     *SerialQueue
	dispatch Dispatcher
	log      *callLog
	// offMain lists the calls that did not run on main.
	offMain []string
}

func (m *fakeManager) dispatcher() Dispatcher {
	if m.dispatch != nil {
		return m.dispatch
	}
	return m.main
}

func (m *fakeManager) checkMain(what string) {
	if !dispatch.IsCurrent(m.main) {
		m.offMain = append(m.offMain, what)
	}
}

func (m *fakeManager) start(handle int64, cfg VideoOutputConfiguration) func() error {
	m.checkMain("Create")
	m.log.add("Create(%d, %s, %s, %v)", handle, ptrString(cfg.Width), ptrString(cfg.Height), cfg.EnableHardwareAcceleration)
	m.main.Async(func() { OnVideoOutputResize(handle, 42, 0, 0) })
	return nil
}

func (m *fakeManager) SetSize(handle int64, width, height *int64) {
	m.checkMain("SetSize")
	m.log.add("SetSize(%d, %s, %s)", handle, ptrString(width), ptrString(height))
}

func (m *fakeManager) Dispose(handle int64) {
	m.checkMain("Dispose")
	m.log.add("Dispose(%d)", handle)
}

// fakeNative swaps the decoder query and the property setter for fakes
// recording into a new log, and returns the log and a fake manager.
func fakeNative(t *testing.T, decoders ...string) (*callLog, *fakeManager) {
	t.Helper()
	log := &callLog{}
	oldQuery, oldSet := queryDecodersHook, setPropertyStringHook
	queryDecodersHook = func(handle int64) map[string]struct{} {
		set := map[string]struct{}{}
		for _, d := range decoders {
			set[d] = struct{}{}
		}
		return set
	}
	setPropertyStringHook = func(h libmpv.Handle, name, value string) int32 {
		log.add("set %s=%s", name, value)
		return 0
	}
	main := NewSerialQueue()
	t.Cleanup(func() {
		main.Close()
		queryDecodersHook, setPropertyStringHook = oldQuery, oldSet
	})
	return log, &fakeManager{main: main, log: log}
}

func equalCalls(t *testing.T, got []string, want ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("calls = %q\nwant    %q", got, want)
	}
}

func TestCreateNativeVideoControllerOrder(t *testing.T) {
	gpu, copyBack := "gpu", "videotoolbox-copy"
	w, h := 320, 240
	fixed := NewVideoControllerConfiguration()
	fixed.Vo, fixed.Hwdec, fixed.Width, fixed.Height = &gpu, &copyBack, &w, &h
	fixed.EnableHardwareAcceleration = false

	for _, c := range []struct {
		name   string
		handle int64
		cfg    VideoControllerConfiguration
		want   []string
	}{
		{"defaults", 1001, NewVideoControllerConfiguration(), []string{
			"set vo=libmpv", "set hwdec=auto", "set vid=auto", "Create(1001, nil, nil, true)",
		}},
		{"configured", 1002, fixed, []string{
			"set vo=gpu", "set hwdec=videotoolbox-copy", "set vid=auto", "Create(1002, 320, 240, false)",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			log, m := fakeNative(t, "aac", "h264")
			ctrl, err := createNativeVideoController(libmpv.Handle(c.handle), c.cfg, m)
			if err != nil {
				t.Fatal(err)
			}
			equalCalls(t, log.take(), c.want...)
			if len(m.offMain) != 0 {
				t.Fatalf("off main: %v", m.offMain)
			}
			// Create returned only after the first resize set the id.
			if id := ctrl.ID(); id != 42 {
				t.Fatalf("ID = %d, want 42", id)
			}
			if w, h := ctrl.Rect(); w != 0 || h != 0 {
				t.Fatalf("Rect = %vx%v, want 0x0", w, h)
			}
			select {
			case <-ctrl.WaitUntilFirstFrameRendered():
				t.Fatal("first frame rendered at 0x0")
			default:
			}

			// The controller keeps the configuration with vo/hwdec filled in.
			if ctrl.configuration.Vo == nil || ctrl.configuration.Hwdec == nil {
				t.Fatalf("configuration = %+v", ctrl.configuration)
			}

			// A sized resize sets the rect and completes the first frame.
			OnVideoOutputResize(c.handle, 42, 64, 48)
			if w, h := ctrl.Rect(); w != 64 || h != 48 {
				t.Fatalf("Rect = %vx%v, want 64x48", w, h)
			}
			select {
			case <-ctrl.WaitUntilFirstFrameRendered():
			default:
				t.Fatal("first frame not rendered after 64x48")
			}
			// A second sized resize does not complete it again (no panic).
			OnVideoOutputResize(c.handle, 43, 96, 64)
			if id := ctrl.ID(); id != 43 {
				t.Fatalf("ID = %d, want 43", id)
			}

			ctrl.Dispose()
			equalCalls(t, log.take(), fmt.Sprintf("Dispose(%d)", c.handle))
			if len(m.offMain) != 0 {
				t.Fatalf("off main: %v", m.offMain)
			}
			nativeVideoControllersMu.Lock()
			_, ok := nativeVideoControllers[c.handle]
			nativeVideoControllersMu.Unlock()
			if ok {
				t.Fatal("controller still cached after Dispose")
			}
		})
	}
}

func TestCreateNativeVideoControllerCached(t *testing.T) {
	log, m := fakeNative(t, "h264")
	ctrl, err := createNativeVideoController(1003, NewVideoControllerConfiguration(), m)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	log.take()

	gpu := "gpu"
	other := NewVideoControllerConfiguration()
	other.Vo = &gpu
	again, err := createNativeVideoController(1003, other, m)
	if err != nil {
		t.Fatal(err)
	}
	if again != ctrl {
		t.Fatal("a new controller for a cached handle")
	}
	equalCalls(t, log.take())

	// The exported entry point returns the cached controller before it
	// touches the manager.
	if again, err := CreateNativeVideoController(1003, other, nil); err != nil || again != ctrl {
		t.Fatalf("CreateNativeVideoController = %p, %v; want %p", again, err, ctrl)
	}
}

func TestCreateNativeVideoControllerNoH264(t *testing.T) {
	log, m := fakeNative(t, "aac", "mp3")
	ctrl, err := createNativeVideoController(1004, NewVideoControllerConfiguration(), m)
	if ctrl != nil || err == nil {
		t.Fatalf("got %p, %v; want an error", ctrl, err)
	}
	want := "[VideoController] is not available. Please use media_kit_libs_***_video instead of media_kit_libs_***_audio."
	if err.Error() != want {
		t.Fatalf("error = %q\nwant    %q", err, want)
	}
	equalCalls(t, log.take())
	nativeVideoControllersMu.Lock()
	_, ok := nativeVideoControllers[1004]
	nativeVideoControllersMu.Unlock()
	if ok {
		t.Fatal("controller cached after the error")
	}
}

// The videoParams listener sends the rotation-swapped dw/dh even when a
// fixed size is configured, and only when it changes.
func TestNativeVideoControllerOnVideoParams(t *testing.T) {
	log, m := fakeNative(t, "h264")
	w, h := 320, 240
	cfg := NewVideoControllerConfiguration()
	cfg.Width, cfg.Height = &w, &h
	ctrl, err := createNativeVideoController(1005, cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	log.take()

	ctrl.OnVideoParams(64, 48, 0)
	ctrl.OnVideoParams(64, 48, 180) // same size: nothing
	ctrl.OnVideoParams(64, 48, 90)
	ctrl.OnVideoParams(48, 64, 270) // swapped to 64x48
	ctrl.OnVideoParams(0, 48, 0)
	ctrl.OnVideoParams(64, 0, 0)
	equalCalls(t, log.take(),
		"SetSize(1005, 64, 48)",
		"SetSize(1005, 48, 64)",
		"SetSize(1005, 64, 48)",
	)

	// The fixed size is still the configured one, so setSize with it is a
	// no-op; clearing it sends the video params size.
	ctrl.SetSize(&w, &h)
	ctrl.SetSize(nil, nil)
	ctrl.SetSize(nil, nil)
	w2, h2 := 100, 50
	ctrl.SetSize(&w2, &h2)
	ctrl.SetSize(&w2, nil)
	equalCalls(t, log.take(),
		"SetSize(1005, 64, 48)",
		"SetSize(1005, 100, 50)",
		"SetSize(1005, 64, 48)",
	)
	if len(m.offMain) != 0 {
		t.Fatalf("off main: %v", m.offMain)
	}

	// After Dispose the subscription is cancelled.
	ctrl.Dispose()
	log.take()
	ctrl.OnVideoParams(320, 200, 0)
	equalCalls(t, log.take())
}

// setSize with nothing known sends "null"s, which the native side parses as
// nil.
func TestNativeVideoControllerSetSizeNull(t *testing.T) {
	log, m := fakeNative(t, "h264")
	w, h := 320, 240
	cfg := NewVideoControllerConfiguration()
	cfg.Width, cfg.Height = &w, &h
	ctrl, err := createNativeVideoController(1006, cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	log.take()
	ctrl.SetSize(nil, nil)
	equalCalls(t, log.take(), "SetSize(1006, nil, nil)")
}

func TestNativeVideoControllerKeepsInitialSizeByValue(t *testing.T) {
	log, m := fakeNative(t, "h264")
	width, height := 640, 480
	cfg := NewVideoControllerConfiguration()
	cfg.Width, cfg.Height = &width, &height
	ctrl, err := createNativeVideoController(1007, cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	log.take()

	width = 320
	ctrl.SetSize(&width, &height)

	equalCalls(t, log.take(), "SetSize(1007, 320, 480)")
}

type pausedSync struct {
	Dispatcher
	armed   atomic.Bool
	entered chan struct{}
	resume  chan struct{}
}

func (d *pausedSync) Sync(f func()) {
	if d.armed.CompareAndSwap(true, false) {
		close(d.entered)
		<-d.resume
	}
	d.Dispatcher.Sync(f)
}

func TestResetSizeUsesVideoParamsAtDispatch(t *testing.T) {
	log, m := fakeNative(t, "h264")
	dispatch := &pausedSync{
		Dispatcher: m.main,
		entered:    make(chan struct{}),
		resume:     make(chan struct{}),
	}
	m.dispatch = dispatch
	width, height := 800, 600
	cfg := NewVideoControllerConfiguration()
	cfg.Width, cfg.Height = &width, &height
	ctrl, err := createNativeVideoController(1008, cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Dispose()
	ctrl.OnVideoParams(320, 240, 0)
	log.take()

	dispatch.armed.Store(true)
	reset := make(chan struct{})
	go func() {
		ctrl.SetSize(nil, nil)
		close(reset)
	}()
	<-dispatch.entered
	ctrl.OnVideoParams(640, 480, 0)
	close(dispatch.resume)
	<-reset
	ctrl.OnVideoParams(640, 480, 0)

	equalCalls(t, log.take(), "SetSize(1008, 640, 480)", "SetSize(1008, 640, 480)")
}

// A resize for an unknown handle is ignored.
func TestOnVideoOutputResizeUnknownHandle(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		OnVideoOutputResize(999999, 1, 2, 3)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("OnVideoOutputResize blocked")
	}
}
