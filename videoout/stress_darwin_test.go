package videoout

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// Every container and codec of testdata/matrix plays on both paths.
func TestFormatMatrix(t *testing.T) {
	entries, err := os.ReadDir(testutil.TestdataPath("matrix"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
			name := ent.Name() + "/" + map[Mode]string{ModeHWOnly: "hw", ModeSWOnly: "sw"}[mode]
			t.Run(name, func(t *testing.T) {
				e := newOutEnv(t)
				if err := e.open(Options{Mode: mode}); err != nil {
					t.Fatal(err)
				}
				dw, dh, _ := load(t, e.h, false, "matrix", ent.Name())
				pb := e.waitFrame(int(dw), int(dh))
				e.n.release(pb)
				hwdec, _ := e.h.GetPropertyString("hwdec-current")
				t.Logf("%dx%d, hwdec-current=%s", dw, dh, hwdec)
				if e.o.Path() == PathNone {
					t.Fatalf("failed: %v", e.o.Err())
				}
				e.finish()
			})
		}
	}
}

// Open, play, and tear down 50 times, while consumers take frames and
// resize: half by Close then destroy, half by the host destroying mpv
// first. Nothing leaks and memory does not grow.
func TestTeardownUnderLoad(t *testing.T) {
	n := 50
	if testing.Short() {
		n = 8
	}
	var base int64
	for i := range n {
		mode := []Mode{ModeHWOnly, ModeSWOnly}[i%2]
		hostFirst := i%4 >= 2
		t.Run(fmt.Sprintf("%d", i), func(t *testing.T) {
			e := newOutEnv(t)
			if err := e.open(Options{Mode: mode}); err != nil {
				t.Fatal(err)
			}
			load(t, e.h, false, "mediakit", "resize.mkv")
			e.n.release(e.waitFrame(e.sizeNow()))
			stop := make(chan struct{})
			var wg sync.WaitGroup
			var taken atomic.Int64
			for g := range 3 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for k := 0; ; k++ {
						select {
						case <-stop:
							return
						default:
						}
						if g == 0 && k%50 == 0 {
							e.o.SetSize(40+k%64, 30+k%48)
						}
						if pb := e.o.CopyPixelBuffer(); pb != 0 {
							taken.Add(1)
							time.Sleep(time.Millisecond) // hold it a while
							e.n.release(pb)
						}
					}
				}()
			}
			time.Sleep(time.Duration(50+i*7%100) * time.Millisecond)
			if hostFirst {
				e.h.TerminateDestroy()
				e.o.Close()
			} else {
				e.o.Close()
				e.h.TerminateDestroy()
			}
			close(stop)
			wg.Wait()
			if taken.Load() == 0 {
				t.Error("no frame taken")
			}
			e.l.assertNoLeaks(t)
		})
		if i == 4 {
			base = int64(testutil.PhysFootprint())
		}
	}
	grew := int64(testutil.PhysFootprint()) - base
	t.Logf("footprint grew %.1f MB over %d teardowns", float64(grew)/(1<<20), n-5)
	if grew > 64<<20 {
		t.Errorf("footprint grew %d MB", grew>>20)
	}
}

// sizeNow returns the Output's frame size once it has one.
func (e *outEnv) sizeNow() (int, int) {
	var w, h int
	waitFor(e.t, "a size", func() bool { w, h = e.o.Size(); return w > 0 })
	return w, h
}

// 200 resizes keep neither IOSurfaces nor memory.
func TestResizeLoop(t *testing.T) {
	for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
		t.Run(map[Mode]string{ModeHWOnly: "hw", ModeSWOnly: "sw"}[mode], func(t *testing.T) {
			e := newOutEnv(t)
			if err := e.open(Options{Mode: mode}); err != nil {
				t.Fatal(err)
			}
			load(t, e.h, true, "mediakit", "quadrants.mkv")
			var kept []uintptr
			var base int64
			for i := range 200 {
				w, h := 64+8*(i%40), 48+6*(i%30)
				e.o.SetSize(w, h)
				pb := e.waitFrame(w, h)
				if i%20 == 0 {
					kept = append(kept, pb) // a host holding old frames
				} else {
					e.n.release(pb)
				}
				if i == 20 {
					base = int64(testutil.PhysFootprint())
				}
			}
			grew := int64(testutil.PhysFootprint()) - base
			t.Logf("footprint grew %.1f MB over 180 resizes", float64(grew)/(1<<20))
			if grew > 16<<20 {
				t.Errorf("footprint grew %d MB", grew>>20)
			}
			e.o.SetSize(10, 10)
			e.n.release(e.waitFrame(10, 10))
			for i, pb := range kept {
				// The host's reference and the pixel buffer's own use of
				// its IOSurface are all that is left.
				if rc, use := e.n.retainCount(pb), testutil.IOSurfaceUseCount(pb); rc != 1 || use > 1 {
					t.Errorf("old frame %d: retain %d, IOSurface use %d", i, rc, use)
				}
				e.n.release(pb)
			}
			e.finish()
		})
	}
}
