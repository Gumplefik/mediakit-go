package videoout

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

func TestWindowsSwitch(t *testing.T) {
	h := winPlayer(t)
	cards, err := Adapters()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) < 2 {
		t.Skip("requires two hardware adapters")
	}
	t.Log(cards)
	o, err := Open(h, Options{GPURegistryID: cards[0].LUID})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "mediakit/quadrants.mkv")
	readers := [2]testutil.D3DReader{{LUID: cards[0].LUID}, {LUID: cards[1].LUID}}
	defer readers[0].Close()
	defer readers[1].Close()
	for j, i := range []int{0, 1, 0, 1, 0} {
		start := time.Now()
		if j == 2 {
			if err := h.SetPropertyString("pause", "yes"); err != nil {
				t.Fatal(err)
			}
		}
		if err := o.SetGPU(cards[i].LUID); err != nil {
			t.Fatal(err)
		}
		if o.Path() != PathHW {
			t.Fatalf("unexpected path: %v", o.Path())
		}
		f := awaitFrame(t, o, func(f *WindowsFrame) bool {
			if f.AdapterLUID != cards[i].LUID {
				return false
			}
			rgb, err := readers[i].Pixel(f.Handle, f.Width, f.Height, true, 8, 8)
			if err != nil {
				t.Fatal(err)
			}
			return rgb[0] > 175 && rgb[1] < 60
		})
		t.Logf("adapter=%s id=%d first valid pixel after %s", cards[i].Name, f.ID, time.Since(start))
		if j == 0 {
			defer f.Release()
			defer func() {
				if _, err := readers[0].Center(f.Handle, f.Width, f.Height, true); err != nil {
					t.Fatal(err)
				}
			}()
		} else {
			f.Release()
		}
		if j == 2 {
			if paused, err := h.GetFlag("pause"); err != nil || !paused {
				t.Fatal("lost pause state", err)
			}
			if err := h.SetPropertyString("pause", "no"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWindowsConsumerFallback(t *testing.T) {
	h := winPlayer(t)
	changes := make(chan Path, 8)
	o, err := Open(h, Options{OnPathChange: func(p Path, _ error) { changes <- p }})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	first := awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 })
	defer first.Release()
	cause := errors.New("consumer could not open shared texture")
	cards, err := Adapters()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range cards {
		if a.LUID == first.AdapterLUID {
			continue
		}
		reader := testutil.D3DReader{LUID: a.LUID}
		_, e := reader.Center(first.Handle, first.Width, first.Height, true)
		reader.Close()
		if e != nil {
			cause = e
			t.Log("real cross-adapter failure:", cause)
		}
		break
	}
	o.ReportFrameError(first.ID, cause)
	for step, path := range []Path{PathSW, PathHW, PathSW, PathHW} {
		select {
		case p := <-changes:
			if p != path {
				t.Fatal("unexpected transition", p, path)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("missing transition", path)
		}
		if path == PathSW {
			awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 && center(t, nil, f)[0] > 150 }).Release()
			if err := o.SetGPU(first.AdapterLUID); err != nil {
				t.Fatal(err)
			}
		} else {
			awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 && f.ID != first.ID }).Release()
			o.ReportFrameError(first.ID, cause)
			if err := o.SetGPU(first.AdapterLUID); err != nil || o.Path() != PathHW {
				t.Fatal("stale failure", err)
			}
			if step == 1 {
				if err := o.SetGPU(^uint64(0)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// Exercise multiple independent ANGLE displays and switching under load.
// Supply a local clip for the optional two-minute run, not a network URL.
func TestWindowsDualStress(t *testing.T) {
	clip := os.Getenv("MEDIAKIT_STRESS_CLIP")
	if clip == "" {
		t.Skip("set MEDIAKIT_STRESS_CLIP to a local video file")
	}
	if _, err := os.Stat(clip); err != nil {
		t.Fatal(err)
	}
	cards, err := Adapters()
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) < 2 {
		t.Skip("requires two hardware adapters")
	}
	ledger := newStorageLedger(t)
	var players [2]*Output
	for i := range players {
		h := winPlayer(t)
		n := realNatives()
		n.record = ledger.record
		o, err := open(h, Options{Mode: ModeHWOnly, GPURegistryID: cards[i].LUID}, n)
		if err != nil {
			t.Fatal(err)
		}
		defer o.Close()
		players[i] = o
		if err := h.Command("loadfile", clip); err != nil {
			t.Fatal(err)
		}
		awaitFrame(t, o, func(f *WindowsFrame) bool { return f.AdapterLUID == cards[i].LUID }).Release()
	}
	start := time.Now()
	switches := 0
	for round := 1; round <= 24; round++ {
		time.Sleep(time.Until(start.Add(time.Duration(round) * 5 * time.Second)))
		i := (round - 1) % 2
		o := players[i]
		last := o.AcquireFrame()
		if last == nil {
			t.Fatal("missing frame", o.Err())
		}
		target := cards[0].LUID
		if target == last.AdapterLUID {
			target = cards[1].LUID
		}
		other := players[1-i]
		n := other.Frames()
		if err := o.SetGPU(target); err != nil {
			t.Fatal(err)
		}
		awaitFrame(t, o, func(f *WindowsFrame) bool { return f.AdapterLUID == target }).Release()
		last.Release()
		awaitFrame(t, other, func(f *WindowsFrame) bool { return other.Frames() > n }).Release()
		switches++
		if round%6 == 0 {
			t.Logf("elapsed=%v switches=%d frames=%d/%d", time.Since(start), switches, players[0].Frames(), players[1].Frames())
		}
	}
	for _, o := range players {
		o.Close()
	}
	ledger.expect()
	t.Logf("%d NT textures created and retired", len(ledger.states))
}

func TestWindowsResizePoolReuse(t *testing.T) {
	h := winPlayer(t)
	ledger := newStorageLedger(t)
	n := realNatives()
	n.record = ledger.record
	o, err := open(h, Options{Mode: ModeHWOnly}, n)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Width == 64 }).Release()
	for i := 0; i < 30; i++ {
		w := 640 + i%3*320
		o.SetSize(w, w*9/16)
		awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Width == w }).Release()
	}
	o.Close()
	ledger.expect()
	if got := len(ledger.states); got != 4*buffersPerSize {
		t.Fatalf("allocated %d textures for four sizes", got)
	}
}

func TestWindowsSwitchAndClose(t *testing.T) {
	h := winPlayer(t)
	o, err := Open(h, Options{})
	if err != nil {
		t.Fatal(err)
	}
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 }).Release()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := o.SetGPU(^uint64(0)); err != nil && !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
		})
	}
	o.Close()
	wg.Wait()
	if !errors.Is(o.SetGPU(0), ErrClosed) {
		t.Fatal("expected ErrClosed")
	}
}

func TestWindowsInvalidAdapter(t *testing.T) {
	h := winPlayer(t)
	const invalid = ^uint64(0)
	if _, err := Open(h, Options{Mode: ModeHWOnly, GPURegistryID: invalid}); !errors.Is(err, ErrNoRenderer) {
		t.Fatalf("invalid hardware-only adapter: %v", err)
	}
	o, err := Open(h, Options{GPURegistryID: invalid})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if o.Path() != PathSW {
		t.Fatalf("invalid adapter did not fall back: %v", o.Path())
	}
	play(t, h, "mediakit/quadrants_rot90.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 && f.Width == 48 && f.Height == 64 }).Release()
	if err := o.SetGPU(0); err != nil {
		t.Fatal(err)
	}
	var reader testutil.D3DReader
	defer reader.Close()
	awaitFrame(t, o, func(f *WindowsFrame) bool {
		if f.Handle == 0 || f.Width != 48 || f.Height != 64 {
			return false
		}
		rgb, err := reader.Pixel(f.Handle, f.Width, f.Height, true, 8, 8)
		if err != nil {
			t.Fatal(err)
		}
		return rgb[1] > 175 && rgb[0] < 50
	}).Release()
}

func TestPendingGPUCoalescing(t *testing.T) {
	o := &Output{frames: new(frames)}
	a := o.enqueueGPU(11)
	if a != o.enqueueGPU(11) {
		t.Fatal("equal requests not merged")
	}
	b := o.enqueueGPU(22)
	c := o.enqueueGPU(11)
	for _, req := range []*gpuRequest{a, b} {
		select {
		case <-req.done:
			if !errors.Is(req.err, ErrSuperseded) {
				t.Fatal(req.err)
			}
		default:
			t.Fatal("pending caller not released")
		}
	}
	if o.frames.pending != c {
		t.Fatal("last adapter request lost")
	}
}

func TestWindowsPendingGPUExecution(t *testing.T) {
	h := winPlayer(t)
	o, err := Open(h, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	o.post(func() { close(started); <-release })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("control thread blocked")
	}
	old := o.enqueueGPU(^uint64(0))
	latest := o.enqueueGPU(0)
	if latest != o.enqueueGPU(0) {
		t.Fatal("identical switch was not merged")
	}
	unblock()
	for _, r := range []*gpuRequest{old, latest} {
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
			t.Fatal("unreleased caller")
		}
	}
	if !errors.Is(old.err, ErrSuperseded) || latest.err != nil || o.Path() != PathHW {
		t.Fatal(old.err, latest.err, o.Path())
	}
}
