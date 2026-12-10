package mediakit

import "testing"

func i64(v int64) *int64 { return &v }

func TestParseVideoOutputConfiguration(t *testing.T) {
	cfg := ParseVideoOutputConfiguration(map[string]any{
		"width":                      "640",
		"height":                     "null",
		"enableHardwareAcceleration": false,
	})
	if cfg.Width == nil || *cfg.Width != 640 || cfg.Height != nil || cfg.EnableHardwareAcceleration {
		t.Fatalf("got %+v", cfg)
	}

	cfg = ParseVideoOutputConfiguration(map[string]any{
		"width": "null", "height": "480", "enableHardwareAcceleration": true,
	})
	if cfg.Width != nil || cfg.Height == nil || *cfg.Height != 480 || !cfg.EnableHardwareAcceleration {
		t.Fatalf("got %+v", cfg)
	}

	for _, bad := range []map[string]any{
		{},
		{"width": 1, "height": "1", "enableHardwareAcceleration": true},
		{"width": "1", "height": "1"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("expected panic for %v", bad)
				}
			}()
			ParseVideoOutputConfiguration(bad)
		}()
	}
}

func TestNewVideoOutputConfiguration(t *testing.T) {
	cfg := NewVideoOutputConfiguration(i64(1), nil, true)
	if *cfg.Width != 1 || cfg.Height != nil || !cfg.EnableHardwareAcceleration {
		t.Fatalf("got %+v", cfg)
	}
}

func TestVideoControllerConfigurationDefaults(t *testing.T) {
	c := NewVideoControllerConfiguration()
	if c.Vo != nil || c.Hwdec != nil || c.Width != nil || c.Height != nil ||
		c.AndroidAttachSurfaceAfterVideoParameters != nil ||
		c.Scale != 1.0 || !c.EnableHardwareAcceleration {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestVideoControllerConfigurationCopyWith(t *testing.T) {
	vo, hwdec, scale, w, hw := "libmpv", "auto", 2.0, 320, false
	c := NewVideoControllerConfiguration().CopyWith(VideoControllerConfigurationChanges{
		Vo: &vo, Hwdec: &hwdec, Scale: &scale, Width: &w, EnableHardwareAcceleration: &hw,
	})
	if *c.Vo != "libmpv" || *c.Hwdec != "auto" || c.Scale != 2.0 || *c.Width != 320 ||
		c.Height != nil || c.EnableHardwareAcceleration {
		t.Fatalf("got %+v", c)
	}
	same := c.CopyWith(VideoControllerConfigurationChanges{})
	if same != c {
		t.Fatalf("empty copyWith changed %+v -> %+v", c, same)
	}
}
