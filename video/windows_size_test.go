package video

import "testing"

func TestWindowsDimensions(t *testing.T) {
	for _, c := range []struct {
		w, h, rot    int64
		sw           bool
		wantW, wantH int
	}{
		{0, 0, 0, false, 1, 1},
		{3840, 2160, 0, false, 3840, 2160},
		{3840, 2160, 0, true, 1920, 1080},
		{1920, 1080, 90, true, 607, 1080},
		{720, 480, 270, false, 480, 720},
		{4096, 1024, 180, true, 1920, 480},
	} {
		w, h, err := windowsDimensions(VideoOutputConfiguration{}, MPVVideoOutParams{Dw: c.w, Dh: c.h, Rotate: c.rot}, c.sw)
		if err != nil || w != c.wantW || h != c.wantH {
			t.Errorf("%+v: got %d x %d, %v", c, w, h, err)
		}
	}
	fixed := int64(65536)
	cfg := VideoOutputConfiguration{Width: &fixed}
	if _, _, err := windowsDimensions(cfg, MPVVideoOutParams{}, false); err == nil {
		t.Fatal("oversized texture accepted")
	}
	if w, h, err := windowsDimensions(cfg, MPVVideoOutParams{Dh: 200}, true); err != nil || w != 1920 || h != 200 {
		t.Fatal(w, h, err)
	}
}
