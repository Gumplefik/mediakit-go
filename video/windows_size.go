package video

import "errors"

func windowsDimensions(cfg VideoOutputConfiguration, p MPVVideoOutParams, sw bool) (int, int, error) {
	s := videoSize(cfg.Width, cfg.Height, func() MPVVideoOutParams { return p })
	w, h := max(1, s.Width), max(1, s.Height)
	if sw {
		// Use floating point here: upstream's integer ratios can produce zero.
		if cfg.Width == nil && cfg.Height == nil {
			scale := min(1, 1920/w, 1080/h)
			w, h = max(1, w*scale), max(1, h*scale)
		}
		w, h = min(1920, w), min(1080, h)
	}
	if w > 16384 || h > 16384 {
		return 0, 0, errors.New("video: size exceeds D3D11 limits")
	}
	return int(w), int(h), nil
}
