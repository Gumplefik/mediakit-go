// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/MPVVideoOutParams.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mpvhelpers

import "github.com/Gumplefik/mediakit-go/internal/libmpv"

// MPVVideoOutParams is MPVVideoOutParams.swift:5-14: mpv's video-out-params
// display width, display height and rotation in degrees.
type MPVVideoOutParams struct {
	Dw     int64
	Dh     int64
	Rotate int64
}

// emptyMPVVideoOutParams is MPVVideoOutParams.empty (MPVVideoOutParams.swift:16-20).
var emptyMPVVideoOutParams = MPVVideoOutParams{Dw: 0, Dh: 0, Rotate: 0}

// mpvVideoOutParamsFromNodeList is MPVVideoOutParams.fromMPVNodeList
// (MPVVideoOutParams.swift:22-52). Only INT64 values for dw, dh and rotate
// are read.
func mpvVideoOutParamsFromNodeList(m *libmpv.NodeList) MPVVideoOutParams {
	var dw, dh, rotate int64

	for i := 0; i < int(m.Num); i++ {
		key := m.Key(i)
		value := m.At(i)

		if libmpv.Format(value.Format) == libmpv.FormatInt64 {
			if key == "dw" {
				dw = value.Int64()
			} else if key == "dh" {
				dh = value.Int64()
			} else if key == "rotate" {
				rotate = value.Int64()
			}
		}
	}

	return MPVVideoOutParams{Dw: dw, Dh: dh, Rotate: rotate}
}
