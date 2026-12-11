package videoout

import (
	"sync"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

func TestSizeTracksPublishedFrame(t *testing.T) {
	e := newOutEnv(t)
	started, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	defer release()
	blockNewSize := sync.OnceFunc(func() {
		close(started)
		<-resume
	})
	render := e.n.renderRender
	e.n.renderRender = func(ctx libmpv.RenderContext, params []libmpv.RenderParam) int32 {
		for _, p := range params {
			if p.Type == libmpv.RenderParamSWSize && *(*[2]int32)(p.Data) == [2]int32{80, 60} {
				blockNewSize()
				break
			}
		}
		return render(ctx, params)
	}
	if err := e.open(Options{Mode: ModeSWOnly}); err != nil {
		t.Fatal(err)
	}
	load(t, e.h, true, "mediakit", "quadrants.mkv")
	e.n.release(e.waitFrame(64, 48))
	e.o.SetSize(80, 60)
	applied := make(chan struct{})
	e.o.post(func() { close(applied) })
	awaitSignal(t, started, "draw at the resized dimensions")
	awaitSignal(t, applied, "control goroutine applying SetSize")
	if w, h := e.o.Size(); w != 64 || h != 48 {
		t.Errorf("Size while the old frame is published = %dx%d, want 64x48", w, h)
	}
	release()
	e.n.release(e.waitFrame(80, 60))
	if w, h := e.o.Size(); w != 80 || h != 60 {
		t.Errorf("Size after publication = %dx%d, want 80x60", w, h)
	}
	e.finish()
	if w, h := e.o.Size(); w != 0 || h != 0 {
		t.Errorf("Size after Close = %dx%d, want 0x0", w, h)
	}
}
