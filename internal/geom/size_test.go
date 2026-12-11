package geom

import "testing"

func TestCGFloatDescription(t *testing.T) {
	for f, want := range map[float64]string{64: "64.0", 48.5: "48.5", 0: "0.0", -1: "-1.0", 1920: "1920.0"} {
		if got := CGFloatDescription(f); got != want {
			t.Errorf("CGFloatDescription(%v) = %q, want %q", f, got, want)
		}
	}
}
