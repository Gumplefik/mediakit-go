package video

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Gumplefik/mediakit-go/internal/cf"
	"github.com/Gumplefik/mediakit-go/internal/cv"
	"github.com/Gumplefik/mediakit-go/internal/testutil"
	"github.com/Gumplefik/mediakit-go/video/internal/texture"
)

// Integration tests of plan §6.2: real libmpv, real CGL/GL, the whole of
// layer 1 driven like media_kit drives it (testplayer_darwin_test.go). Each
// check runs for the HW path (enableHardwareAcceleration: true, TextureHW)
// and the SW path (TextureSW).
//
// Note: "HW" is the OpenGL render path. With hwdec=auto, mpv decodes these
// tiny H.264 clips in software on both paths (hwdec-current = "no").

// quadrant is a probe point of quadrants.mkv and its expected colour.
type quadrant struct {
	name string
	x, y int
	rgb  [3]int
}

var (
	red   = [3]int{255, 0, 0}
	green = [3]int{0, 255, 0}
	blue  = [3]int{0, 0, 255}
	white = [3]int{255, 255, 255}
	black = [3]int{0, 0, 0}
)

// quadrantCentres are the centres of the four 32x24 quadrants of the 64x48
// buffer, in buffer coordinates (row 0 first).
var quadrantCentres = []quadrant{
	{"top-left", 16, 12, red},
	{"top-right", 48, 12, green},
	{"bottom-left", 16, 36, blue},
	{"bottom-right", 48, 36, white},
}

// colourTolerance is the per-channel tolerance against the source colours
// (BT.601/709 limited-range conversion).
const colourTolerance = 24

// pathTolerance is the per-channel tolerance between the HW and SW paths.
const pathTolerance = 8

func near(a, b [3]int, tol int) bool {
	for i := range a {
		if d := a[i] - b[i]; d > tol || d < -tol {
			return false
		}
	}
	return true
}

// checkColours checks the probe points of im against their colours.
func checkColours(t *testing.T, im bgraImage, probes []quadrant) {
	t.Helper()
	for _, q := range probes {
		if got := im.rgb(q.x, q.y); !near(got, q.rgb, colourTolerance) {
			t.Errorf("%s (%d,%d) = %v, want %v ±%d", q.name, q.x, q.y, got, q.rgb, colourTolerance)
		}
	}
}

// firstQuadrantsImage plays quadrants.mkv and returns its first 64x48 frame.
func firstQuadrantsImage(t *testing.T, hw bool) (*testPlayer, bgraImage) {
	t.Helper()
	p := newTestPlayer(t, hw)
	p.load(testdataPath("mediakit", "quadrants.mkv"), false)
	pb := p.waitBuffer(64, 48)
	defer cf.Release(pb)
	return p, readBGRA(t, pb)
}

// §6.2 item 1: the first frame gives a 64x48 BGRA buffer, after a
// TextureFrameAvailable.
func TestIntegrationFirstFrame(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("mediakit", "quadrants.mkv"), false)
		n := p.waitResize(0, 64, 48)
		p.waitFrame(n)
		pb := p.waitBuffer(0, 0)
		defer cf.Release(pb)
		if w, h := cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb); w != 64 || h != 48 {
			t.Fatalf("pixel buffer = %dx%d, want 64x48", w, h)
		}
		if f := pixelBufferGetPixelFormatType(pb); f != cv.PixelFormatType32BGRA {
			t.Fatalf("pixel format = %#x, want BGRA %#x", f, cv.PixelFormatType32BGRA)
		}
		for _, e := range p.reg.snapshot() {
			if e.kind == "TextureFrameAvailable" && e.id != p.id {
				t.Errorf("%v: want id %d", e, p.id)
			}
		}
	})
}

// §6.2 item 2: each quadrant centre is within ±24 of its colour, and the two
// paths agree within ±8.
func TestIntegrationPixels(t *testing.T) {
	images := map[bool]bgraImage{}
	forEachPath(t, func(t *testing.T, hw bool) {
		_, im := firstQuadrantsImage(t, hw)
		checkColours(t, im, quadrantCentres)
		for _, q := range quadrantCentres {
			t.Logf("%s = %v", q.name, im.rgb(q.x, q.y))
		}
		images[hw] = im
	})
	hwIm, okHW := images[true]
	swIm, okSW := images[false]
	if !okHW || !okSW {
		t.Skip("a path did not produce a frame")
	}
	for _, q := range quadrantCentres {
		if a, b := hwIm.rgb(q.x, q.y), swIm.rgb(q.x, q.y); !near(a, b, pathTolerance) {
			t.Errorf("%s: HW %v, SW %v; want within ±%d", q.name, a, b, pathTolerance)
		}
	}
}

// §6.2 item 3: orientation of the buffer handed to the host (R§10.3, the
// path without FLIP_Y).
//
// Finding (libmpv 0.42.0, macOS, observed 2026-12-10): on BOTH paths buffer
// row 0 is the TOP of the picture: red (top-left of the source) is in row 0
// at the left, blue (bottom-left) in the last row. TextureHW renders into its
// FBO with mpv's default FLIP_Y = 0 and the IOSurface-backed CVPixelBuffer
// reads top-down; TextureSW writes top-down. The port does not flip; layer 2
// can sample both paths the same way, row 0 = top.
func TestIntegrationOrientation(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		_, im := firstQuadrantsImage(t, hw)
		checkColours(t, im, []quadrant{
			{"row 0, left", 16, 0, red},
			{"row 0, right", 48, 0, green},
			{"last row, left", 16, im.h - 1, blue},
			{"last row, right", 48, im.h - 1, white},
		})
	})
}

// §6.2 item 4: the display-matrix rotation of quadrants_rot90.mp4.
//
// Findings (libmpv 0.42.0): mpv reports video-params rotate = 270 for the
// ffmpeg display rotation 90 (90° counter-clockwise). NativeVideoController
// swaps dw/dh, so both paths get a 48x64 buffer and VideoOutput.Resize
// reports 48x64.
//   - HW: the picture is rotated 90° counter-clockwise: green top-left, white
//     top-right, red bottom-left, blue bottom-right.
//   - SW: the picture is NOT rotated. mpv's software renderer (the "sw"
//     render API) ignores the rotation, so the 64x48 picture is scaled to
//     48x36 and letterboxed, upright, into the 48x64 buffer, with black bars
//     at the top and bottom. Upstream passes the same parameters, so
//     media_kit's SW path on macOS shows rotated videos unrotated as well.
//     The port keeps it.
func TestIntegrationRotation(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("mediakit", "quadrants_rot90.mp4"), false)
		p.waitResize(0, 48, 64)
		pb := p.waitBuffer(48, 64)
		im := readBGRA(t, pb)
		cf.Release(pb)

		if got := p.videoParamsSeen(); !slices.Contains(got, videoParams{dw: 64, dh: 48, rotate: 270}) {
			t.Errorf("video-params = %v, want {64 48 270}", got)
		}
		if w, h := p.ctrl.Rect(); w != 48 || h != 64 {
			t.Errorf("Rect = %vx%v, want 48x64", w, h)
		}
		if hw {
			// Quadrants of 24x32, rotated 90° counter-clockwise.
			checkColours(t, im, []quadrant{
				{"top-left", 12, 16, green},
				{"top-right", 36, 16, white},
				{"bottom-left", 12, 48, red},
				{"bottom-right", 36, 48, blue},
			})
			return
		}
		// Upright 48x36 picture in rows 14-49 (quadrants of 24x18).
		checkColours(t, im, []quadrant{
			{"top bar", 24, 4, black},
			{"top-left", 12, 23, red},
			{"top-right", 36, 23, green},
			{"bottom-left", 12, 41, blue},
			{"bottom-right", 36, 41, white},
			{"bottom bar", 24, 59, black},
		})
	})
}

// workerContexts returns the texture contexts the VideoOutput's texture owns,
// read on its worker, where Resize and Render run.
func (p *testPlayer) workerContexts() []any {
	var out []any
	testutil.OnWorker(p.vo.worker, func() {
		var ok bool
		if out, ok = texture.OwnedContexts(p.vo.texture); !ok {
			// Errorf, not Fatalf: this runs on the VideoOutput's worker.
			p.t.Errorf("texture is %T", p.vo.texture)
		}
	})
	return out
}

// §6.2 item 5: a resolution change mid-stream gives a new buffer size, the
// same texture id and 3 new contexts.
func TestIntegrationResize(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("mediakit", "resize.mkv"), false)
		n := p.waitResize(0, 64, 48)
		pb := p.waitBuffer(64, 48)
		cf.Release(pb)
		before := p.workerContexts()
		if len(before) != 3 {
			t.Fatalf("%d contexts at 64x48, want 3", len(before))
		}

		p.waitResize(n, 96, 64)
		pb = p.waitBuffer(96, 64)
		cf.Release(pb)
		after := p.workerContexts()
		if len(after) != 3 {
			t.Fatalf("%d contexts at 96x64, want 3", len(after))
		}
		for _, c := range after {
			if slices.Contains(before, c) {
				t.Errorf("context %p survived the resize", c)
			}
		}

		registers := 0
		for _, e := range p.reg.snapshot() {
			switch e.kind {
			case "Register":
				registers++
			case "Resize", "TextureFrameAvailable":
				if e.id != p.id {
					t.Errorf("%v: want id %d", e, p.id)
				}
			}
		}
		if registers != 1 {
			t.Errorf("%d Registers, want 1", registers)
		}
		if got := p.ctrl.ID(); got != p.id {
			t.Errorf("ID = %d after the resize, want %d", got, p.id)
		}
		if w, h := p.ctrl.Rect(); w != 96 || h != 64 {
			t.Errorf("Rect = %vx%v, want 96x64", w, h)
		}
	})
}

// §6.2 item 6: testdata/anamorphic.mkv (64x48, SAR 4:3) renders at its
// display size 85x48.
func TestIntegrationAnamorphic(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("anamorphic.mkv"), false)
		p.waitResize(0, 85, 48)
		pb := p.waitBuffer(85, 48)
		cf.Release(pb)
		if got := p.videoParamsSeen(); !slices.Contains(got, videoParams{dw: 85, dh: 48}) {
			t.Errorf("video-params = %v, want dw/dh 85x48", got)
		}
		if w, h := p.ctrl.Rect(); w != 85 || h != 48 {
			t.Errorf("Rect = %vx%v, want 85x48", w, h)
		}
	})
}

// §6.2 item 7: every file of testdata/matrix renders at least one frame.
func TestIntegrationMatrix(t *testing.T) {
	files, err := filepath.Glob(testdataPath("matrix", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no matrix files: %v", err)
	}
	for _, name := range []string{
		"avi_mjpeg_pcm.avi",
		"mkv_h264_aac.mkv",
		"mkv_hevc_aac.mkv",
		"mp4_vp9_opus.mp4",
		"ts_hevc_aac.ts",
		"webm_av1_opus.webm",
		"webm_vp9_opus.webm",
	} {
		if !slices.Contains(files, testdataPath("matrix", name)) {
			t.Errorf("missing matrix fixture %s", name)
		}
	}
	if t.Failed() {
		return
	}
	forEachPath(t, func(t *testing.T, hw bool) {
		for _, file := range files {
			t.Run(filepath.Base(file), func(t *testing.T) {
				p := newTestPlayer(t, hw)
				p.load(file, false)
				p.waitFrame(0)
				pb := p.waitBuffer(0, 0)
				w, h := cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb)
				cf.Release(pb)
				if w == 0 || h == 0 {
					t.Fatalf("pixel buffer = %dx%d", w, h)
				}
				hwdec, _ := p.h.GetPropertyString("hwdec-current")
				codec, _ := p.h.GetPropertyString("video-codec")
				t.Logf("%dx%d, hwdec-current=%s, codec=%s", w, h, hwdec, codec)
			})
		}
	})
}

// retainCounts returns the CFGetRetainCount of each buffer.
func retainCounts(pbs []uintptr) []int {
	out := make([]int, len(pbs))
	for i, pb := range pbs {
		out[i] = cf.GetRetainCount(pb)
	}
	return out
}

// §6.2 item 8: Dispose, then mpv_terminate_destroy, does not crash, and the
// buffers the host still holds end with the host's own references only.
func TestIntegrationTeardown(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("mediakit", "quadrants.mkv"), true)
		n := p.waitResize(0, 64, 48)

		// Copies from several frames, as Flutter holds them.
		held := map[uintptr]int{}
		var all []uintptr
		for range 4 {
			n = p.waitFrame(n)
			pb := p.texture().CopyPixelBuffer()
			if pb == 0 {
				t.Fatal("CopyPixelBuffer = 0 after a frame")
			}
			held[pb]++
			all = append(all, pb)
		}
		pbs := slices.Sorted(func(yield func(uintptr) bool) {
			for pb := range held {
				if !yield(pb) {
					return
				}
			}
		})
		t.Logf("%d distinct buffers held; retain counts while playing: %v", len(pbs), retainCounts(pbs))

		p.close()

		for _, pb := range pbs {
			if got := cf.GetRetainCount(pb); got != held[pb] {
				t.Errorf("buffer %#x: retain count %d after teardown, want the host's %d", pb, got, held[pb])
			}
		}
		for _, pb := range all {
			cf.Release(pb)
		}
	})
}

// §6.2 item 9: repeated resizes and the texture cache (R§2.4 #1). It logs
// what it sees and does not fail on the leak.
//
// For each size the host keeps one +1 copy of a buffer. After the later
// resizes have released those buffers' contexts, any reference beyond the
// host's own (on the CVPixelBuffer, or on its IOSurface beyond the one the
// buffer holds) and any IOSurface use count above 1 belongs to someone else.
//
// Finding (libmpv 0.42.0, macOS, observed 2026-12-10), after 6 resizes away
// from 64x48 and back:
//   - HW: every stale CVPixelBuffer has only the host's reference (pb=1), but
//     every stale IOSurface has one extra retain and one extra use count
//     (iosurface=2 use=2): the CVOpenGLTextureCache keeps the surfaces of
//     released CVOpenGLTextures, so the cache entries grow with every resize
//     (measured on the one buffer held per size; each resize replaces 3
//     contexts). They drop to iosurface=1
//     use=1 once TextureHW.Close flushes and releases the cache. This is the
//     upstream leak of OpenGLHelpers.swift:210-213; the port keeps it.
//   - SW: no texture cache; stale buffers have no foreign references.
func TestIntegrationLeakObservation(t *testing.T) {
	sizes := [][2]int{{64, 48}, {80, 60}, {96, 72}, {112, 84}, {128, 96}, {144, 108}, {160, 120}}
	forEachPath(t, func(t *testing.T, hw bool) {
		p := newTestPlayer(t, hw)
		p.load(testdataPath("mediakit", "quadrants.mkv"), true)
		n := p.waitResize(0, 64, 48)
		cf.Release(p.waitBuffer(64, 48))

		var held []uintptr
		defer func() {
			for _, pb := range held {
				cf.Release(pb)
			}
		}()
		for _, s := range sizes[1:] {
			w, h := s[0], s[1]
			p.ctrl.SetSize(&w, &h)
			n = p.waitResize(n, float64(w), float64(h))
			held = append(held, p.waitBuffer(uint(w), uint(h)))
		}
		// Back to the first size, so every held buffer is stale.
		w, h := sizes[0][0], sizes[0][1]
		p.ctrl.SetSize(&w, &h)
		p.waitResize(n, float64(w), float64(h))
		pb := p.waitBuffer(uint(w), uint(h))
		cf.Release(pb)

		// report logs the references on the held buffers and returns how many
		// belong to someone other than the host: extra CVPixelBuffer retains,
		// and extra IOSurface retains or use counts.
		report := func(when string) (foreignPB, foreignSurf int) {
			var lines []string
			for _, pb := range held {
				c := cf.GetRetainCount(pb)
				foreignPB += c - 1
				line := fmt.Sprintf("%dx%d pb=%d", cv.PixelBufferGetWidth(pb), cv.PixelBufferGetHeight(pb), c)
				if surf := cv.PixelBufferGetIOSurface(pb); surf != 0 {
					sc, use := cf.GetRetainCount(surf), int(ioSurfaceUseCount(surf))
					foreignSurf += (sc - 1) + (use - 1)
					line += fmt.Sprintf(" iosurface=%d use=%d", sc, use)
				}
				lines = append(lines, line)
			}
			t.Logf("%s (%s, %d stale buffers): foreign references: buffers %d, IOSurfaces %d; %v",
				when, pathName(hw), len(held), foreignPB, foreignSurf, lines)
			return foreignPB, foreignSurf
		}
		// While playing, only the HW texture cache may hold stale surfaces
		// (the kept upstream leak); nothing may hold the buffers themselves.
		if foreignPB, foreignSurf := report("stale"); foreignPB != 0 || (!hw && foreignSurf != 0) {
			t.Errorf("stale buffers have foreign references: buffers %d, IOSurfaces %d", foreignPB, foreignSurf)
		}
		p.close()
		// After teardown only the host's own references may remain.
		if foreignPB, foreignSurf := report("after teardown"); foreignPB != 0 || foreignSurf != 0 {
			t.Errorf("references left after teardown: buffers %d, IOSurfaces %d", foreignPB, foreignSurf)
		}
	})
}
