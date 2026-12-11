// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/MPVHelpers.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

// Package mpvhelpers ports MPVHelpers and MPVVideoOutParams.
package mpvhelpers

import (
	"fmt"
	"log"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// CheckError ports MPVHelpers.CheckError (MPVHelpers.swift:10-15).
// port: keep the upstream log and return the status as an error. The
// initializer can then clean up before invoking the exit handler.
func CheckError(status int32) error {
	if status < 0 {
		message := libmpv.ErrorString(int(status))
		log.Printf("MPVHelpers: error: %s", message)
		return fmt.Errorf("mpv: %s (%d)", message, status)
	}
	return nil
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
