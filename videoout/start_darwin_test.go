package videoout

import (
	"slices"
	"testing"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/testutil"
)

// mpv often publishes a video's size only after its video output handed
// over the first frame, and waits up to 0.2 s for each frame to be
// rendered. Before the size is known videoout has no buffers: it must have
// mpv skip the frame rather than leave it waiting, or every file starts
// 0.2 s late (about 270 ms instead of 60 here).
func TestPlaybackStartsWithoutWaitingForTheSize(t *testing.T) {
	file := testutil.TestdataPath("mediakit", "quadrants.mkv")
	for _, mode := range []Mode{ModeHWOnly, ModeSWOnly} {
		t.Run(map[Mode]string{ModeHWOnly: "hw", ModeSWOnly: "sw"}[mode], func(t *testing.T) {
			var starts []time.Duration
			for i := range 4 {
				e := newOutEnv(t)
				if err := e.open(Options{Mode: mode}); err != nil {
					t.Fatal(err)
				}
				if err := e.h.SetPropertyString("pause", "no"); err != nil {
					t.Fatal(err)
				}
				t0 := time.Now()
				if err := e.h.Command("loadfile", file); err != nil {
					t.Fatal(err)
				}
				waitFor(t, "playback", func() bool {
					pos, err := e.h.GetDouble("time-pos")
					return err == nil && pos > 0
				})
				if i > 0 { // the first warms libmpv and the decoders up
					starts = append(starts, time.Since(t0))
				}
				e.finish()
			}
			slices.Sort(starts)
			if median := starts[len(starts)/2]; median > 150*time.Millisecond {
				t.Errorf("playback started after %v (median of %v), want well under mpv's 0.2 s render wait", median, starts)
			}
		})
	}
}
