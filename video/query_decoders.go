// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/lib/src/utils/query_decoders.dart, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

import (
	"sync"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// queryDecodersLock is _lock (query_decoders.dart:67).
var queryDecodersLock sync.Mutex

// queryDecodersSet is _decoders (query_decoders.dart:68).
var queryDecodersSet map[string]struct{}

// queryDecodersHook is what NativeVideoController calls.
//
// port: test seam; tests swap it for a fake decoder list.
var queryDecodersHook = queryDecoders

// queryDecoders returns the list of available decoders available in
// libavcodec. Takes raw address to mpv_handle* as handle
// (query_decoders.dart:15-65).
//
// https://mpv.io/manual/stable/#command-interface-decoder-list
//
// port: each result is immutable after it is returned. An empty result is retried
// with a fresh map on the next call.
func queryDecoders(handle int64) map[string]struct{} {
	queryDecodersLock.Lock()
	defer queryDecodersLock.Unlock()

	if len(queryDecodersSet) != 0 {
		return queryDecodersSet
	}

	// port: NativeLibrary.ensureInitialized() and DynamicLibrary.open: the
	// caller has loaded libmpv (it owns an mpv_handle).
	mpv := libmpv.Handle(handle)

	decoders := make(map[string]struct{})
	// port: calloc<mpv_node>() is a zeroed Node.
	var data libmpv.Node
	// The return value is ignored, as upstream.
	mpv.GetPropertyNode("decoder-list", &data)
	if libmpv.Format(data.Format) == libmpv.FormatNodeArray {
		list := data.List()
		for i := 0; i < int(list.Num); i++ {
			decoder := list.At(i)
			if libmpv.Format(decoder.Format) == libmpv.FormatNodeMap {
				var name *string
				m := decoder.List()
				for j := 0; j < int(m.Num); j++ {
					k := m.Key(j)
					v := m.At(j)
					if k == "codec" && libmpv.Format(v.Format) == libmpv.FormatString {
						if name == nil {
							s := v.String()
							name = &s
						}
					}
					if k == "driver" && libmpv.Format(v.Format) == libmpv.FormatString {
						if name == nil {
							s := v.String()
							name = &s
						}
					}
				}
				if name != nil {
					decoders[*name] = struct{}{}
				}
			}
		}
	}
	libmpv.FreeNodeContents(&data)
	queryDecodersSet = decoders

	return queryDecodersSet
}
