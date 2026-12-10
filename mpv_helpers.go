// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/MPVHelpers.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mediakit

import (
	"log"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// checkError is MPVHelpers.checkError (MPVHelpers.swift:10-15).
func checkError(status int32) {
	if status < 0 {
		log.Printf("MPVHelpers: error: %s", libmpv.ErrorString(int(status)))
		// port: exit(1) goes through the exit handler.
		exit(1)
	}
}

// GetVideoOutParams is MPVHelpers.getVideoOutParams (MPVHelpers.swift:17-37).
// It reads mpv's video-out-params property; the zero value when it is not
// available.
func GetVideoOutParams(handle libmpv.Handle) MPVVideoOutParams {
	var node libmpv.Node
	defer libmpv.FreeNodeContents(&node)

	// The return value is ignored, as upstream.
	handle.GetPropertyNode("video-out-params", &node)

	if libmpv.Format(node.Format) != libmpv.FormatNodeMap {
		return emptyMPVVideoOutParams
	}

	m := node.List()
	if m.Num == 0 {
		return emptyMPVVideoOutParams
	}

	return mpvVideoOutParamsFromNodeList(m)
}
