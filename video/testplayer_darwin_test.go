package video

import (
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// The integration harness: a Go stand-in for media_kit's Player (R§2.5) and
// the Flutter host around layer 1.

// testdataPath returns the path of a file under the repository's testdata.
func testdataPath(parts ...string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(append([]string{filepath.Dir(file), "..", "testdata"}, parts...)...)
}

// playerProperties are the properties media_kit's Player sets right after
// mpv_initialize on macOS with the default PlayerConfiguration
// (media_kit/lib/src/player/native/player/real.dart:2458-2516, defaults from
// platform_player.dart:536-559), in source order. The Android-only `ao` is
// left out; the PlayerConfiguration-based entries follow the fixed ones.
func playerProperties() [][2]string {
	const bufferSize = 32 * 1024 * 1024
	protocolWhitelist := []string{"udp", "rtp", "tcp", "tls", "data", "file", "http", "https", "crypto"}
	return [][2]string{
		{"idle", "yes"},
		{"pause", "yes"},
		{"keep-open", "yes"},
		{"audio-display", "no"},
		{"network-timeout", "5"},
		{"scale", "bilinear"},
		{"dscale", "bilinear"},
		{"dither", "no"},
		{"cache", "yes"},
		{"cache-on-disk", "yes"},
		{"hr-seek", "yes"},
		{"hr-seek-framedrop", "no"},
		{"correct-downscaling", "no"},
		{"linear-downscaling", "no"},
		{"sigmoid-upscaling", "no"},
		{"hdr-compute-peak", "no"},
		{"subs-fallback", "yes"},
		{"subs-with-matching-audio", "yes"},
		// !configuration.osc
		{"osc", "no"},
		{"osd-level", "0"},
		{"title", "package:media_kit"},
		{"demuxer-max-bytes", strconv.Itoa(bufferSize)},
		{"demuxer-max-back-bytes", strconv.Itoa(bufferSize)},
		{"vo", "null"},
		{"demuxer-lavf-o", strings.Join([]string{
			"seg_max_retry=5",
			"strict=experimental",
			"allowed_extensions=ALL",
			"protocol_whitelist=[" + strings.Join(protocolWhitelist, ",") + "]",
		}, ",")},
		// configuration.libass == false
		{"sub-ass", "no"},
		{"sub-visibility", "no"},
		{"secondary-sub-visibility", "no"},
	}
}

// videoParams is one video-params event as forwarded to OnVideoParams.
type videoParams struct{ dw, dh, rotate int64 }

// testPlayer is an mpv handle initialised like media_kit's Player, with a
// NativeVideoController attached through a recording host.
type testPlayer struct {
	t      *testing.T
	hw     bool
	h      libmpv.Handle
	handle int64
	main   *SerialQueue
	reg    *recordingRegistry
	m      *VideoOutputManager
	ctrl   *NativeVideoController
	vo     *VideoOutput
	id     int64

	paramsMu sync.Mutex
	params   []videoParams

	stop       chan struct{}
	eventsDone chan struct{}
	closed     bool
}

// videoParamsReply is the reply userdata of the video-params observation.
const videoParamsReply = 1

// mpvErrorPropertyNotFound is MPV_ERROR_PROPERTY_NOT_FOUND.
const mpvErrorPropertyNotFound int32 = -8

// newTestPlayer runs media_kit's Player init and then
// NativeVideoController.create with enableHardwareAcceleration = hw. Nothing
// is loaded yet. The player is torn down at the end of the test unless the
// test calls close itself.
func newTestPlayer(t *testing.T, hw bool) *testPlayer {
	t.Helper()
	if err := libmpv.Load(); errors.Is(err, libmpv.ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	if err := cv.Load(); err != nil {
		t.Fatal(err)
	}
	if err := cf.Load(); err != nil {
		t.Fatal(err)
	}

	// Player._create: the options set before mpv_initialize.
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	if c := h.SetOptionStringRaw("vid", "no"); c != 0 {
		h.TerminateDestroy()
		t.Fatalf("set option vid = %d", c)
	}
	if err := h.Initialize(); err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}
	// The properties after it.
	for _, kv := range playerProperties() {
		if c := h.SetPropertyStringRaw(kv[0], kv[1]); c != 0 {
			// media_kit ignores these results. A libmpv built without Lua
			// (media_kit's prebuilt macOS packages) has no osc property.
			if kv[0] == "osc" && c == mpvErrorPropertyNotFound {
				continue
			}
			h.TerminateDestroy()
			t.Fatalf("set property %s=%s: %s", kv[0], kv[1], libmpv.ErrorString(int(c)))
		}
	}
	// PlayerConfiguration(muted: true): _setPropertyDouble('volume', 0). The
	// test media must not make noise; it does not touch video.
	if c := h.SetPropertyStringRaw("volume", "0"); c != 0 {
		h.TerminateDestroy()
		t.Fatalf("set volume = %d", c)
	}
	// The Player observes video-params as a node from its creation
	// (real.dart:2543).
	if err := h.ObserveProperty(videoParamsReply, "video-params", libmpv.FormatNode); err != nil {
		h.TerminateDestroy()
		t.Fatal(err)
	}

	p := &testPlayer{
		t:          t,
		hw:         hw,
		h:          h,
		handle:     int64(h),
		main:       NewSerialQueue(),
		reg:        newRecordingRegistry(),
		stop:       make(chan struct{}),
		eventsDone: make(chan struct{}),
	}
	p.m = NewVideoOutputManager(p.reg, p.main, func(handle, id int64, width, height float64) {
		p.reg.onResize(handle, id, width, height)
		OnVideoOutputResize(handle, id, width, height)
	})

	cfg := NewVideoControllerConfiguration()
	cfg.EnableHardwareAcceleration = hw
	// The test goroutine is not main, so create may block on main.
	ctrl, err := CreateNativeVideoController(h, cfg, p.m)
	if err != nil {
		p.main.Close()
		h.TerminateDestroy()
		t.Fatal(err)
	}
	p.ctrl = ctrl
	p.id = ctrl.ID()
	p.main.Sync(func() { p.vo = p.m.videoOutputs[p.handle] })
	if p.vo == nil {
		t.Fatal("no video output after create")
	}

	go p.eventLoop()
	t.Cleanup(p.close)
	return p
}

// eventLoop is the Player's event handler, reduced to video-params. It
// forwards dw/dh/rotate to OnVideoParams from this goroutine, which main never
// waits on.
//
// The Dart handler reads the node out of the event (real.dart:2060-2100);
// libmpv.Event does not decode nodes, so this reads the property again on
// the change notification, which gives the same or a newer value.
func (p *testPlayer) eventLoop() {
	defer close(p.eventsDone)
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		ev := p.h.WaitEvent(1)
		switch ev.ID {
		case libmpv.EventShutdown:
			return
		case libmpv.EventPropertyChange:
			if ev.ReplyUserdata == videoParamsReply {
				p.onVideoParams()
			}
		}
	}
}

func (p *testPlayer) onVideoParams() {
	var node libmpv.Node
	if p.h.GetPropertyNode("video-params", &node) != 0 {
		// Unavailable: the event has MPV_FORMAT_NONE, which Dart skips.
		return
	}
	defer libmpv.FreeNodeContents(&node)
	if libmpv.Format(node.Format) != libmpv.FormatNodeMap {
		return
	}
	get := func(key string) int64 {
		v := node.List().Lookup(key)
		if v == nil || libmpv.Format(v.Format) != libmpv.FormatInt64 {
			return 0
		}
		return v.Int64()
	}
	vp := videoParams{dw: get("dw"), dh: get("dh"), rotate: get("rotate")}
	p.paramsMu.Lock()
	p.params = append(p.params, vp)
	p.paramsMu.Unlock()
	p.ctrl.OnVideoParams(vp.dw, vp.dh, vp.rotate)
}

// videoParamsSeen returns the video-params events forwarded so far.
func (p *testPlayer) videoParamsSeen() []videoParams {
	p.paramsMu.Lock()
	defer p.paramsMu.Unlock()
	return append([]videoParams(nil), p.params...)
}

// load does loadfile and pause=no. With loop, loop-file=inf is set first
// (a test addition, so frames keep coming after the file's end).
func (p *testPlayer) load(file string, loop bool) {
	p.t.Helper()
	if loop {
		if c := p.h.SetPropertyStringRaw("loop-file", "inf"); c != 0 {
			p.t.Fatalf("set loop-file = %d", c)
		}
	}
	if err := p.h.Command("loadfile", file); err != nil {
		p.t.Fatal(err)
	}
	if c := p.h.SetPropertyStringRaw("pause", "no"); c != 0 {
		p.t.Fatalf("set pause = %d", c)
	}
}

// texture returns the registered texture.
func (p *testPlayer) texture() Texture {
	tex := p.reg.texture(p.id)
	if tex == nil {
		p.t.Fatalf("no texture registered under %d", p.id)
	}
	return tex
}

// waitBuffer polls CopyPixelBuffer until it returns a buffer of w×h (any
// size if w is 0) and returns it, +1 retained: the caller CFReleases it.
func (p *testPlayer) waitBuffer(w, h uint) uintptr {
	p.t.Helper()
	tex := p.texture()
	deadline := time.Now().Add(10 * time.Second)
	var lastW, lastH uint
	for {
		if pb := tex.CopyPixelBuffer(); pb != 0 {
			lastW, lastH = cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
			if w == 0 || (lastW == w && lastH == h) {
				return pb
			}
			cf.Release(pb)
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("no %dx%d pixel buffer within 10s (last %dx%d); events: %v", w, h, lastW, lastH, p.reg.snapshot())
		}
		select {
		case <-p.reg.changed:
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// waitResize waits for a Resize(w×h) from index from on and returns the index
// past it.
func (p *testPlayer) waitResize(from int, w, h float64) int {
	p.t.Helper()
	return p.reg.waitFor(p.t, from, "Resize("+strconv.Itoa(int(w))+"x"+strconv.Itoa(int(h))+")", func(e voEvent) bool {
		return e.kind == "Resize" && e.w == w && e.h == h
	})
}

// waitFrame waits for a TextureFrameAvailable from index from on and returns
// the index past it.
func (p *testPlayer) waitFrame(from int) int {
	p.t.Helper()
	return p.reg.waitFor(p.t, from, "TextureFrameAvailable", func(e voEvent) bool {
		return e.kind == "TextureFrameAvailable"
	})
}

// close tears the player down as the host does: Dispose, wait for the texture
// to close, stop the event loop, mpv_terminate_destroy, then stop main.
func (p *testPlayer) close() {
	if p.closed {
		return
	}
	p.closed = true
	p.ctrl.Dispose()
	select {
	case <-p.vo.closed:
	case <-time.After(10 * time.Second):
		// Terminating mpv with a live render context aborts the process.
		p.t.Errorf("texture not closed within 10s of Dispose; mpv handle leaked")
		return
	}
	close(p.stop)
	p.h.Wakeup()
	<-p.eventsDone
	p.h.TerminateDestroy()
	p.main.Close()
}

// pathName names an HW/SW subtest.
func pathName(hw bool) string {
	if hw {
		return "HW"
	}
	return "SW"
}

// forEachPath runs f as an HW and an SW subtest.
func forEachPath(t *testing.T, f func(t *testing.T, hw bool)) {
	for _, hw := range []bool{true, false} {
		t.Run(pathName(hw), func(t *testing.T) { f(t, hw) })
	}
}

// bgraImage is a tightly packed copy of a BGRA pixel buffer.
type bgraImage struct {
	w, h int
	px   []byte
}

// rgb returns the R, G, B of pixel (x, y), row 0 being the buffer's first.
func (im bgraImage) rgb(x, y int) [3]int {
	o := (y*im.w + x) * 4
	return [3]int{int(im.px[o+2]), int(im.px[o+1]), int(im.px[o])}
}

// readBGRA locks pb read-only, copies its BGRA pixels at its stride and
// unlocks it.
func readBGRA(t *testing.T, pb uintptr) bgraImage {
	t.Helper()
	const readOnly = 1 // kCVPixelBufferLock_ReadOnly
	if f := pixelBufferGetPixelFormatType(pb); f != cv.PixelFormatType32BGRA {
		t.Fatalf("pixel format = %#x, want BGRA %#x", f, cv.PixelFormatType32BGRA)
	}
	if c := cv.PixelBufferLockBaseAddress(pb, readOnly); c != 0 {
		t.Fatalf("CVPixelBufferLockBaseAddress = %d", c)
	}
	defer cv.PixelBufferUnlockBaseAddress(pb, readOnly)
	w, h := cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
	stride := cv.PixelBufferGetBytesPerRow(pb)
	src := unsafe.Slice((*byte)(cv.PixelBufferGetBaseAddress(pb)), stride*h)
	im := bgraImage{w: int(w), h: int(h), px: make([]byte, 0, w*h*4)}
	for y := uint(0); y < h; y++ {
		im.px = append(im.px, src[y*stride:y*stride+w*4]...)
	}
	return im
}

// Test-only bindings that internal/cv and internal/cf do not have.
var (
	testBindOnce                    sync.Once
	cvPixelBufferGetPixelFormatType func(pb uintptr) uint32
	ioSurfaceGetUseCount            func(s uintptr) int32
)

func bindTestOnly() {
	testBindOnce.Do(func() {
		cvLib, err := purego.Dlopen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&cvPixelBufferGetPixelFormatType, cvLib, "CVPixelBufferGetPixelFormatType")
		ioLib, err := purego.Dlopen("/System/Library/Frameworks/IOSurface.framework/IOSurface", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&ioSurfaceGetUseCount, ioLib, "IOSurfaceGetUseCount")
	})
}

// pixelBufferGetPixelFormatType is CVPixelBufferGetPixelFormatType.
func pixelBufferGetPixelFormatType(pb uintptr) uint32 {
	bindTestOnly()
	return cvPixelBufferGetPixelFormatType(pb)
}

// ioSurfaceUseCount is IOSurfaceGetUseCount.
func ioSurfaceUseCount(s uintptr) int32 {
	bindTestOnly()
	return ioSurfaceGetUseCount(s)
}
