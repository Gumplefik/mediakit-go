package videoout

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/angle"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

func winPlayer(t *testing.T) libmpv.Handle {
	t.Helper()
	h := newWinPlayer(t)
	t.Cleanup(h.TerminateDestroy)
	return h
}

func newWinPlayer(t *testing.T) libmpv.Handle {
	t.Helper()
	path := os.Getenv("MEDIAKIT_MPV_DLL")
	if path == "" {
		t.Skip("set MEDIAKIT_MPV_DLL to test Windows playback")
	}
	if err := libmpv.Load(path); err != nil {
		t.Fatal(err)
	}
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"vo": "libmpv", "ao": "null", "loop-file": "inf"} {
		if err := h.SetOptionString(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	return h
}

func play(t *testing.T, h libmpv.Handle, name string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if _, err := os.Stat(p); err != nil {
		p = filepath.Join("..", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if err := h.Command("loadfile", p); err != nil {
		t.Fatal(err)
	}
}

func center(t *testing.T, d *testutil.D3DReader, f *WindowsFrame) [3]byte {
	t.Helper()
	if f.Handle != 0 {
		rgb, err := d.Center(f.Handle, f.Width, f.Height, true)
		if err != nil {
			t.Fatal(err)
		}
		return rgb
	}
	i := 4 * (f.Width*(f.Height/2) + f.Width/2)
	if f.BGRA[i+3] != 255 {
		t.Fatal("transparent software pixel")
	}
	return [3]byte{f.BGRA[i+2], f.BGRA[i+1], f.BGRA[i]}
}

func awaitFrame(t *testing.T, o *Output, check func(*WindowsFrame) bool) *WindowsFrame {
	t.Helper()
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); {
		if err := o.Err(); err != nil {
			t.Fatal(err)
		}
		if f := o.AcquireFrame(); f != nil {
			if check(f) {
				return f
			}
			f.Release()
		}
		time.Sleep(15 * time.Millisecond)
	}
	w, h := o.Size()
	t.Fatalf("timeout: path=%v frames=%d size=%dx%d", o.Path(), o.Frames(), w, h)
	return nil
}

func TestWindowsOutput(t *testing.T) {
	for _, path := range []Path{PathSW, PathHW} {
		t.Run(path.String(), func(t *testing.T) {
			h := winPlayer(t)
			var notices atomic.Int32
			mode := ModeSWOnly
			if path == PathHW {
				mode = ModeHWOnly
			}
			n := realNatives()
			ledger := newStorageLedger(t)
			n.record = ledger.record
			o, err := open(h, Options{Mode: mode, OnFrame: func() { notices.Add(1) }}, n)
			if err != nil {
				t.Fatal(err)
			}
			defer o.Close()
			if o.Path() != path || o.AcquireFrame() != nil {
				t.Fatal("wrong initial state")
			}
			play(t, h, "rgb.mp4")
			var d testutil.D3DReader
			defer d.Close()
			var held *WindowsFrame
			for i, w := range []int{64, 96, 64} {
				if i == 1 {
					o.SetSize(96, 72)
				} else if i == 2 {
					o.SetSize(0, 0)
				}
				for c := 0; c < 3; c++ {
					f := awaitFrame(t, o, func(f *WindowsFrame) bool {
						if f.Width != w || f.Height != w*3/4 {
							return false
						}
						if (f.Handle != 0) != (path == PathHW) {
							t.Fatal("wrong backing")
						}
						rgb := center(t, &d, f)
						return rgb[c] > 150 && rgb[(c+1)%3] < 50 && rgb[(c+2)%3] < 50
					})
					if held == nil {
						held = f
						defer held.Release()
					} else {
						f.Release()
					}
				}
			}
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() { o.Close() })
			}
			wg.Wait()
			if o.AcquireFrame() != nil || notices.Load() == 0 || o.Path() != PathNone || !errors.Is(o.Err(), ErrClosed) {
				t.Fatal("invalid close state")
			}
			if rgb := center(t, &d, held); rgb[0] < 150 {
				t.Fatalf("held frame changed: %v", rgb)
			}
			if held.Handle != 0 {
				ledger.expect(held.ID)
			}
			held.Release()
			held.Release()
			ledger.expect()
		})
	}
}

func TestWindowsFallback(t *testing.T) {
	h := winPlayer(t)
	n := realNatives()
	fault := errors.New("injected GPU failure")
	var fail atomic.Bool
	n.publish = func(g *angle.Surface, s *angle.Shared) error {
		if fail.Load() {
			return fault
		}
		return g.Publish(s)
	}
	changed := make(chan error, 2)
	o, err := open(h, Options{OnPathChange: func(p Path, err error) { changed <- err }}, n)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	held := awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 })
	defer held.Release()
	fail.Store(true)
	select {
	case cause := <-changed:
		if !errors.Is(cause, fault) {
			t.Fatal(cause)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("no path change")
	}
	var d testutil.D3DReader
	defer d.Close()
	f := awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 && center(t, &d, f)[1] > 150 })
	f.Release()
	if o.Path() != PathSW {
		t.Fatal(o.Path())
	}
	center(t, &d, held)
}

func TestWindowsStartupFallback(t *testing.T) {
	h := winPlayer(t)
	n := realNatives()
	missing := errors.New("ANGLE unavailable")
	n.newTarget = func(int, int, uint64) (*angle.Surface, error) { return nil, missing }
	if _, err := open(h, Options{Mode: ModeHWOnly}, n); !errors.Is(err, ErrNoRenderer) || !errors.Is(err, missing) {
		t.Fatal(err)
	}
	o, err := open(h, Options{}, n)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if o.Path() != PathSW {
		t.Fatal(o.Path())
	}
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return len(f.BGRA) > 0 }).Release()
}

func TestWindowsOrientation(t *testing.T) {
	for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
		t.Run(map[Mode]string{ModeHWOnly: "hw", ModeSWOnly: "sw"}[mode], func(t *testing.T) {
			h := winPlayer(t)
			o, err := Open(h, Options{Mode: mode})
			if err != nil {
				t.Fatal(err)
			}
			defer o.Close()
			var d testutil.D3DReader
			defer d.Close()
			for _, c := range []struct {
				file string
				w, h int
				want string
			}{
				{"quadrants.mkv", 64, 48, "RGBW"},
				{"quadrants_rot90.mp4", 48, 64, "GWRB"},
			} {
				play(t, h, "mediakit/"+c.file)
				var last string
				awaitFrame(t, o, func(f *WindowsFrame) bool {
					if f.Width != c.w || f.Height != c.h {
						return false
					}
					last = ""
					for i := range 4 {
						x, y := (1+2*(i%2))*c.w/4, (1+2*(i/2))*c.h/4
						var rgb [3]byte
						if f.Handle != 0 {
							var err error
							rgb, err = d.Pixel(f.Handle, c.w, c.h, true, x, y)
							if err != nil {
								t.Fatal(err)
							}
						} else {
							j := 4 * (y*c.w + x)
							rgb = [3]byte{f.BGRA[j+2], f.BGRA[j+1], f.BGRA[j]}
						}
						switch {
						case rgb[0] > 175 && rgb[1] > 175 && rgb[2] > 175:
							last += "W"
						case rgb[0] > 175:
							last += "R"
						case rgb[1] > 175:
							last += "G"
						case rgb[2] > 175:
							last += "B"
						default:
							last += "?"
						}
					}
					return last != "????"
				}).Release()
				if last != c.want {
					t.Fatalf("%s: got %s want %s", c.file, last, c.want)
				}
			}
		})
	}
}

func TestWindowsPoolPressure(t *testing.T) {
	h := winPlayer(t)
	o, err := Open(h, Options{Mode: ModeHWOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	ids := map[uint64]bool{}
	var held []*WindowsFrame
	for range buffersPerSize {
		f := awaitFrame(t, o, func(f *WindowsFrame) bool { return !ids[f.ID] })
		held = append(held, f)
		ids[f.ID] = true
		defer f.Release()
	}
	n := o.Frames()
	time.Sleep(200 * time.Millisecond)
	if o.Frames() != n {
		t.Fatal("held slot overwritten")
	}
	held[0].Release()
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.ID == held[0].ID }).Release()
}

func TestWindowsCloseFromCallback(t *testing.T) {
	h := winPlayer(t)
	done := make(chan struct{})
	ready := make(chan *Output, 1)
	o, err := Open(h, Options{Mode: ModeSWOnly, OnFrame: func() {
		out := <-ready
		out.Close()
		close(done)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ready <- o
	play(t, h, "rgb.mp4")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("callback close blocked")
	}
}

func TestWindowsMissingANGLE(t *testing.T) {
	if os.Getenv("MEDIAKIT_TEST_NO_ANGLE") != "1" {
		t.Skip("run from a directory without ANGLE DLLs")
	}
	h := winPlayer(t)
	o, err := Open(h, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if o.Path() != PathSW {
		t.Fatalf("expected SW, got %v", o.Path())
	}
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 && center(t, nil, f)[0] > 150 }).Release()
}

func TestWindowsHostShutdown(t *testing.T) {
	h := newWinPlayer(t)
	o, err := Open(h, Options{Mode: ModeHWOnly})
	if err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 }).Release()
	h.TerminateDestroy()
	if !errors.Is(o.Err(), ErrShutdown) {
		t.Fatal(o.Err())
	}
}

func TestWindowsTerminateOnClose(t *testing.T) {
	h := newWinPlayer(t)
	o, err := Open(h, Options{Mode: ModeSWOnly, TerminateOnClose: true})
	if err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 }).Release()
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
}

// Track storage IDs instead of probing a released handle value, which may
// already have been reused by another player or by the driver.
type storageLedger struct {
	t      *testing.T
	mu     sync.Mutex
	states map[uint64]bool
}

func newStorageLedger(t *testing.T) *storageLedger {
	return &storageLedger{t: t, states: make(map[uint64]bool)}
}

func (l *storageLedger) record(id uint64, created bool, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	live, seen := l.states[id]
	if err != nil || created && seen || !created && !live {
		l.t.Errorf("id=%d created=%v previous=%v err=%v", id, created, live, err)
	}
	l.states[id] = created
}

func (l *storageLedger) expect(ids ...uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var count int
	for _, live := range l.states {
		if live {
			count++
		}
	}
	if count != len(ids) {
		l.t.Errorf("live storage count %d want %d", count, len(ids))
	}
	for _, id := range ids {
		if !l.states[id] {
			l.t.Errorf("released storage %d too early", id)
		}
	}
}

func TestWindowsFailedRebind(t *testing.T) {
	h := winPlayer(t)
	n := realNatives()
	ledger := newStorageLedger(t)
	n.record = ledger.record
	bind := n.resizeTarget
	n.resizeTarget = func(g *angle.Surface, w, h int) error {
		if w == 123 {
			return errors.New("injected EGL target binding failure")
		}
		return bind(g, w, h)
	}
	o, err := open(h, Options{}, n)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	play(t, h, "rgb.mp4")
	f := awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle != 0 })
	defer f.Release()
	o.SetSize(123, 92)
	awaitFrame(t, o, func(f *WindowsFrame) bool { return f.Handle == 0 && f.Width == 123 && center(t, nil, f)[0] > 150 }).Release()
	ledger.expect(f.ID)
	f.Release()
	ledger.expect()
}
