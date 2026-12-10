// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/VideoOutputConfiguration.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mediakit

import "strconv"

// VideoOutputConfiguration is VideoOutputConfiguration.swift:1-9 (class and
// init). A nil Width/Height is Swift's Int64? nil.
type VideoOutputConfiguration struct {
	Width                      *int64
	Height                     *int64
	EnableHardwareAcceleration bool
}

// NewVideoOutputConfiguration is the typed constructor
// (VideoOutputConfiguration.swift:5-13).
func NewVideoOutputConfiguration(width, height *int64, enableHardwareAcceleration bool) VideoOutputConfiguration {
	return VideoOutputConfiguration{
		Width:                      width,
		Height:                     height,
		EnableHardwareAcceleration: enableHardwareAcceleration,
	}
}

// ParseVideoOutputConfiguration is VideoOutputConfiguration.fromDict
// (VideoOutputConfiguration.swift:15-30). width/height are strings
// (Int64(str) is nil for "null"), enableHardwareAcceleration is a bool.
//
// port: Swift's force casts (as!) trap on a missing key or wrong type; the
// unchecked Go type assertions below panic likewise.
func ParseVideoOutputConfiguration(dict map[string]any) VideoOutputConfiguration {
	widthStr := dict["width"].(string)
	heightStr := dict["height"].(string)
	enableHardwareAcceleration := dict["enableHardwareAcceleration"].(bool)

	return NewVideoOutputConfiguration(parseInt64(widthStr), parseInt64(heightStr), enableHardwareAcceleration)
}

// parseInt64 is Swift's Int64(String): nil when the string is not an integer.
func parseInt64(s string) *int64 {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}
