// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/VideoOutput.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mediakit

// videoSize is VideoOutput.videoSize (VideoOutput.swift:183-201). params is
// called at most once, and only when width or height is nil, as upstream calls
// MPVHelpers.getVideoOutParams(handle) (GetVideoOutParams) after the
// fixed-size check.
func videoSize(width, height *int64, params func() MPVVideoOutParams) Size {
	// fixed size
	if width != nil && height != nil {
		return Size{
			Width:  float64(*width),
			Height: float64(*height),
		}
	}

	p := params()
	var w, h int64
	if width != nil {
		w = *width
	} else if p.Rotate == 0 || p.Rotate == 180 {
		w = p.Dw
	} else {
		w = p.Dh
	}
	if height != nil {
		h = *height
	} else if p.Rotate == 0 || p.Rotate == 180 {
		h = p.Dh
	} else {
		h = p.Dw
	}
	return Size{Width: float64(w), Height: float64(h)}
}
