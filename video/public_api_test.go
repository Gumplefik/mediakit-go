package video_test

import "github.com/Gumplefik/mediakit-go/video"

// A host in another module can use a handle from its own libmpv binding.
var (
	_ func(...string) error                                                                                                      = video.LoadLibMPV
	_ func(video.MPVHandle, video.VideoControllerConfiguration, *video.VideoOutputManager) (*video.NativeVideoController, error) = video.CreateNativeVideoController
	_ func(video.MPVHandle) video.MPVVideoOutParams                                                                              = video.GetVideoOutParams
	_                                                                                                                            = video.MPVHandle(uintptr(0))
)
