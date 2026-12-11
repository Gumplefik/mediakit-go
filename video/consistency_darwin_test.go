//go:build darwin && mediakit_trace

package video

import (
	"fmt"
	"github.com/Gumplefik/mediakit-go/internal/trace"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Consistency tests of plan §6.3: the port makes the same native calls, with
// the same arguments, in the same order and on the same thread roles as
// media_kit's Swift code. The goldens in testdata/trace are written by hand
// from the upstream source; a mismatch is a port bug, never a reason to edit
// a golden away from the source.

// readGolden reads testdata/trace/name: blank lines and lines starting with
// '#' are skipped, and a trailing "  # ..." comment is cut off.
func readGolden(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "trace", name))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "  #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		out = append(out, line)
	}
	return out
}

// refPattern matches a normalised ref other than kind#nil.
var refPattern = regexp.MustCompile(`\b([a-z]+)#(\d+)`)

// callName returns the function of a "role: fn(args)" record.
func callName(record string) string {
	_, rest, _ := strings.Cut(record, ": ")
	fn, _, _ := strings.Cut(rest, "(")
	return fn
}

// renumber numbers the refs of records afresh, per kind in order of first
// use. The current phases never create another object of the same kind after
// releasing one, except for temporary dictionaries. Keeping other identities
// exposes repeated releases. A second-resize phase must split destruction
// from creation or record object births to distinguish reused GL names or
// addresses from repeated releases.
func renumber(records []string) []string {
	last := map[string]int{}
	canon := map[string]string{}
	out := make([]string, len(records))
	for i, r := range records {
		releases := callName(r) == "CFRelease"
		var ended []string
		out[i] = refPattern.ReplaceAllStringFunc(r, func(m string) string {
			kind, _, _ := strings.Cut(m, "#")
			c, ok := canon[m]
			if !ok {
				last[kind]++
				c = fmt.Sprintf("%s#%d", kind, last[kind])
				canon[m] = c
			}
			if releases && kind == "dict" {
				ended = append(ended, m)
			}
			return c
		})
		for _, m := range ended {
			delete(canon, m)
		}
	}
	return out
}

func TestRenumberPreservesRepeatedPixelBufferRelease(t *testing.T) {
	records := []string{
		"other: CFRelease(pb#8)",
		"other: CFRelease(pb#8)",
		"other: CFRelease(pb#9)",
	}
	want := []string{
		"other: CFRelease(pb#1)",
		"other: CFRelease(pb#1)",
		"other: CFRelease(pb#2)",
	}
	if got := renumber(records); !slices.Equal(got, want) {
		t.Fatalf("renumber = %q, want %q", got, want)
	}
}

// unifiedDiff returns a unified diff (whole-phase context) from want to got.
func unifiedDiff(wantName string, want, got []string) string {
	// Longest common subsequence table.
	n, m := len(want), len(got)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if want[i] == got[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ port trace\n@@ -1,%d +1,%d @@\n", wantName, n, m)
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && want[i] == got[j]:
			b.WriteString(" " + want[i] + "\n")
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			b.WriteString("-" + want[i] + "\n")
			i++
		default:
			b.WriteString("+" + got[j] + "\n")
			j++
		}
	}
	return b.String()
}

// checkPhase compares records, renumbered, against the golden lines.
func checkPhase(t *testing.T, phase, golden string, want, records []string) {
	t.Helper()
	got := renumber(records)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s does not match %s:\n%s", phase, golden, unifiedDiff(golden, want, got))
	}
}

// markOnWorker runs trace.Mark(name) as a job on the VideoOutput's worker and
// waits for it, so the marker falls between two worker jobs.
func (p *testPlayer) markOnWorker(name string) {
	done := make(chan struct{})
	p.vo.worker.Enqueue(func() {
		defer close(done)
		trace.Mark(name)
	})
	<-done
}

// waitQuiet waits until no registry event came for d, at most 10s.
func (p *testPlayer) waitQuiet(d time.Duration) {
	deadline := time.After(10 * time.Second)
	for {
		select {
		case <-p.reg.changed:
		case <-time.After(d):
			return
		case <-deadline:
			return
		}
	}
}

// consistencyTrace plays quadrants.mkv to its end through the Task 11 harness
// and returns the trace with the phase markers "== create", "== resize" and
// "== dispose". The update callbacks mpv makes from its own threads (role
// other) are dropped: they are not part of any phase.
func consistencyTrace(t *testing.T, hw bool) []string {
	t.Helper()
	trace.Start()
	stopped := false
	defer func() {
		if !stopped {
			trace.Stop()
		}
	}()

	trace.Mark("create")
	p := newTestPlayer(t, hw)
	p.markOnWorker("resize")
	p.load(testdataPath("mediakit", "quadrants.mkv"), false)
	n := p.waitResize(0, 64, 48)
	for range 3 {
		n = p.waitFrame(n)
	}
	p.waitQuiet(300 * time.Millisecond)
	p.markOnWorker("dispose")
	p.close()
	records := trace.Stop()
	stopped = true

	var out []string
	for _, r := range records {
		if r == "other: mpv_update_callback()" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// splitPhases slices records at the "== name" markers.
func splitPhases(t *testing.T, records []string, names ...string) map[string][]string {
	t.Helper()
	phases := map[string][]string{}
	cur := ""
	for _, r := range records {
		if name, ok := strings.CutPrefix(r, "== "); ok {
			cur = name
			phases[cur] = []string{}
			continue
		}
		if cur == "" {
			t.Fatalf("record before the first marker: %s", r)
		}
		phases[cur] = append(phases[cur], r)
	}
	for _, name := range names {
		if _, ok := phases[name]; !ok {
			t.Fatalf("no %q marker in the trace", name)
		}
	}
	return phases
}

// checkFrames compares records, which must be whole renders, render by
// render against the frame golden, and returns how many it compared.
func checkFrames(t *testing.T, phase, golden string, want, records []string) int {
	t.Helper()
	frames := 0
	for len(records) > 0 {
		k := min(len(want), len(records))
		frames++
		checkPhase(t, fmt.Sprintf("%s frame %d", phase, frames), golden, want, records[:k])
		records = records[k:]
	}
	return frames
}

// checkFrameRotation checks raw trace identities before per-frame renumbering.
func checkFrameRotation(t *testing.T, hw bool, records []string) {
	t.Helper()
	call := "CVPixelBufferLockBaseAddress"
	if hw {
		call = "glBindFramebuffer"
	}
	var buffers [3]string
	n := 0
	for _, record := range records {
		if callName(record) != call {
			continue
		}
		ref := refPattern.FindString(record)
		if ref == "" {
			continue // HW unbinds the FBO with name 0 after each frame.
		}
		if n < len(buffers) {
			if slices.Contains(buffers[:n], ref) {
				t.Fatalf("frame %d reused %s before cycling through three buffers", n+1, ref)
			}
			buffers[n] = ref
		} else if want := buffers[n%len(buffers)]; ref != want {
			t.Fatalf("frame %d rendered into %s, want %s", n+1, ref, want)
		}
		n++
	}
	if n < len(buffers) {
		t.Fatalf("observed %d frame targets, want at least %d", n, len(buffers))
	}
}

// TestConsistencyTrace checks the create, resize, frame and dispose phases of
// both paths against their goldens. One _updateCallback job resizes and then
// renders (VideoOutput.swift:160-175), so the resize phase is the resize
// golden followed by renders; every render, there and in any job that runs
// between the dispose marker and the worker's cancel, must equal the frame
// golden.
func TestConsistencyTrace(t *testing.T) {
	forEachPath(t, func(t *testing.T, hw bool) {
		prefix := "sw"
		if hw {
			prefix = "hw"
		}
		golden := func(phase string) (string, []string) {
			name := prefix + "_" + phase + ".golden"
			return name, readGolden(t, name)
		}
		createName, create := golden("create")
		resizeName, resize := golden("resize")
		frameName, frame := golden("frame")
		disposeName, dispose := golden("dispose")

		phases := splitPhases(t, consistencyTrace(t, hw), "create", "resize", "dispose")

		checkPhase(t, "create", createName, create, phases["create"])

		play := phases["resize"]
		k := min(len(resize), len(play))
		checkPhase(t, "resize", resizeName, resize, play[:k])
		frames := checkFrames(t, "resize", frameName, frame, play[k:])
		t.Logf("%d renders after the resize", frames)
		if frames < 3 {
			t.Errorf("%d renders after the resize, want at least 3", frames)
		}

		// Renders that ran between the dispose marker and the cancel.
		rest := phases["dispose"]
		w := 0
		for w < len(rest) && strings.HasPrefix(rest[w], "worker: ") {
			w++
		}
		if n := checkFrames(t, "dispose", frameName, frame, rest[:w]); n > 0 {
			t.Logf("%d renders after the dispose marker", n)
		}
		checkFrameRotation(t, hw, slices.Concat(play[k:], rest[:w]))
		checkPhase(t, "dispose", disposeName, dispose, rest[w:])
	})
}

// TestConsistencyPixels compares the first frame of each path with frame 0
// of quadrants.mkv decoded by ffmpeg to BGRA, per quadrant centre. mpv and
// ffmpeg convert and scale differently, hence a per-quadrant tolerance.
func TestConsistencyPixels(t *testing.T) {
	const ffmpeg = "/usr/local/bin/ffmpeg"
	if _, err := os.Stat(ffmpeg); err != nil {
		t.Skipf("ffmpeg not installed: %v", err)
	}
	video := testdataPath("mediakit", "quadrants.mkv")
	raw, err := exec.Command(ffmpeg, "-i", video, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "bgra", "-").Output()
	if err != nil {
		t.Fatalf("ffmpeg: %v", err)
	}
	const w, h = 64, 48
	if len(raw) != w*h*4 {
		t.Fatalf("ffmpeg wrote %d bytes, want %d (64x48 BGRA)", len(raw), w*h*4)
	}
	ref := bgraImage{w: w, h: h, px: raw}

	forEachPath(t, func(t *testing.T, hw bool) {
		_, im := firstQuadrantsImage(t, hw)
		for _, q := range quadrantCentres {
			got, want := im.rgb(q.x, q.y), ref.rgb(q.x, q.y)
			if !near(got, want, colourTolerance) {
				t.Errorf("%s (%d,%d) = %v, ffmpeg %v, want within ±%d", q.name, q.x, q.y, got, want, colourTolerance)
			}
		}
	})
}
