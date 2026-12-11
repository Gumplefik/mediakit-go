package video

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
		{"both fixed", i64(640), i64(480), 90, Size{Width: 640, Height: 480}, false},
		{"rotate 0", nil, nil, 0, Size{Width: dw, Height: dh}, true},
		{"rotate 90", nil, nil, 90, Size{Width: dh, Height: dw}, true},
		{"rotate 180", nil, nil, 180, Size{Width: dw, Height: dh}, true},
		{"rotate 270", nil, nil, 270, Size{Width: dh, Height: dw}, true},
		{"width only rotate 0", i64(100), nil, 0, Size{Width: 100, Height: dh}, true},
		{"width only rotate 90", i64(100), nil, 90, Size{Width: 100, Height: dw}, true},
		{"height only rotate 270", nil, i64(50), 270, Size{Width: dh, Height: 50}, true},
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
