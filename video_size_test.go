package mediakit

import "testing"

func TestVideoSize(t *testing.T) {
	const dw, dh = 1920, 1080
	for _, tc := range []struct {
		name          string
		width, height *int64
		rotate        int64
		want          Size
		wantCalled    bool
	}{
		{"both fixed", i64(640), i64(480), 90, Size{640, 480}, false},
		{"rotate 0", nil, nil, 0, Size{dw, dh}, true},
		{"rotate 90", nil, nil, 90, Size{dh, dw}, true},
		{"rotate 180", nil, nil, 180, Size{dw, dh}, true},
		{"rotate 270", nil, nil, 270, Size{dh, dw}, true},
		{"width only rotate 0", i64(100), nil, 0, Size{100, dh}, true},
		{"width only rotate 90", i64(100), nil, 90, Size{100, dw}, true},
		{"height only rotate 270", nil, i64(50), 270, Size{dh, 50}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := 0
			got := videoSize(tc.width, tc.height, func() MPVVideoOutParams {
				called++
				return MPVVideoOutParams{Dw: dw, Dh: dh, Rotate: tc.rotate}
			})
			if got != tc.want {
				t.Errorf("got %+v want %+v", got, tc.want)
			}
			if (called == 1) != tc.wantCalled || called > 1 {
				t.Errorf("params called %d times", called)
			}
		})
	}
}

func TestCGFloatDescription(t *testing.T) {
	for f, want := range map[float64]string{64: "64.0", 48.5: "48.5", 0: "0.0", -1: "-1.0", 1920: "1920.0"} {
		if got := cgFloatDescription(f); got != want {
			t.Errorf("cgFloatDescription(%v) = %q, want %q", f, got, want)
		}
	}
}
