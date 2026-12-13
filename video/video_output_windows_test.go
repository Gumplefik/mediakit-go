package video

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

type winRegistry struct {
	id      int64
	current *WindowsTexture
	frames  chan sample
	reader  testutil.D3DReader
}

type sample struct {
	w, h int
	gpu  bool
	rgb  [3]byte
	err  error
}

func (r *winRegistry) Register(t Texture) int64 { r.current = t.(*WindowsTexture); r.id++; return r.id }
func (r *winRegistry) Unregister(id int64)      { r.current = nil }
func (r *winRegistry) TextureFrameAvailable(id int64) {
	r.current.ReadFrame(func(f WindowsFrame) {
		if f.Width <= 1 || f.Height <= 1 {
			return
		}
		x := sample{w: f.Width, h: f.Height, gpu: f.Handle != 0}
		if x.gpu {
			x.rgb, x.err = r.reader.Center(f.Handle, f.Width, f.Height, false)
		} else {
			i := 4 * ((f.Height/2)*f.Width + f.Width/2)
			copy(x.rgb[:], f.RGB0[i:i+3])
		}
		select {
		case r.frames <- x:
		default:
		}
	})
}

func TestWindowsTextureRetirement(t *testing.T) {
	o := &winOutput{pixels: make([]byte, 64)}
	if err := o.resize(2, 2); err != nil {
		t.Fatal(err)
	}
	old := o.tex
	if !old.ReadFrame(func(f WindowsFrame) {
		if len(f.RGB0) != 16 || cap(f.RGB0) != 16 {
			t.Fatal(f)
		}
	}) {
		t.Fatal("missing frame")
	}
	if err := o.resize(3, 3); err != nil {
		t.Fatal(err)
	}
	if old.ReadFrame(func(WindowsFrame) { t.Fatal("retired frame") }) {
		t.Fatal("stale texture")
	}
}

func TestWindowsPlayback(t *testing.T) {
	path := os.Getenv("MEDIAKIT_MPV_DLL")
	if path == "" {
		t.Skip("set MEDIAKIT_MPV_DLL to libmpv-2.dll")
	}
	if err := LoadLibMPV(path); err != nil {
		t.Fatal(err)
	}
	fallback := os.Getenv("MEDIAKIT_TEST_NO_ANGLE") == "1"
	for _, hw := range []bool{false, true} {
		t.Run(map[bool]string{false: "software", true: "ANGLE"}[hw], func(t *testing.T) {
			h, err := libmpv.Create()
			if err != nil {
				t.Fatal(err)
			}
			defer h.TerminateDestroy()
			for k, v := range map[string]string{"vo": "libmpv", "ao": "null", "loop-file": "inf"} {
				if err := h.SetOptionString(k, v); err != nil {
					t.Fatal(err)
				}
			}
			if err := h.Initialize(); err != nil {
				t.Fatal(err)
			}
			q := NewSerialQueue()
			defer q.Close()
			reg := &winRegistry{frames: make(chan sample, 8)}
			defer reg.reader.Close()
			m := NewVideoOutputManager(reg, q, nil)
			q.Sync(func() { err = m.start(int64(h), VideoOutputConfiguration{EnableHardwareAcceleration: hw})() })
			if err != nil {
				t.Fatal(err)
			}
			defer q.Sync(func() { m.Dispose(int64(h)) })
			fixture := "testdata/rgb.mp4"
			if _, err := os.Stat(fixture); os.IsNotExist(err) {
				fixture = "../testdata/rgb.mp4"
			}
			fixture, err = filepath.Abs(fixture)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(fixture); err != nil {
				t.Fatal(err)
			}
			if err := h.Command("loadfile", fixture); err != nil {
				t.Fatal(err)
			}
			for step, size := range [][2]int{{64, 48}, {96, 72}, {64, 48}} {
				deadline := time.After(6 * time.Second)
				next := 0
				for next < 3 {
					select {
					case f := <-reg.frames:
						if f.err != nil {
							t.Fatal(f.err)
						}
						if f.gpu != (hw && !fallback) {
							t.Fatalf("wrong render path: %+v", f)
						}
						if f.w != size[0] || f.h != size[1] {
							continue
						}
						if f.rgb[next] > 90 && f.rgb[(next+1)%3] < 65 && f.rgb[(next+2)%3] < 65 {
							t.Logf("%dx%d RGB %v", f.w, f.h, f.rgb)
							next++
						}
					case <-deadline:
						t.Fatalf("missing color %d at %v", next, size)
					}
				}
				if step == 1 {
					q.Sync(func() { m.SetSize(int64(h), nil, nil) })
				} else if step == 0 {
					w, height := int64(96), int64(72)
					q.Sync(func() { m.SetSize(int64(h), &w, &height) })
				}
			}
		})
	}
}
