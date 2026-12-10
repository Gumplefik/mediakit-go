// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/lib/src/video_controller/platform_video_controller.dart, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mediakit

// VideoControllerConfiguration is the configurable options for customizing
// the VideoController behavior (platform_video_controller.dart:62-135).
// Nil pointer fields are Dart's null.
type VideoControllerConfiguration struct {
	// Vo sets the --vo property (https://mpv.io/manual/stable/#options-vo) on
	// native backend.
	//
	// Default: Platform specific.
	//   - Windows, GNU/Linux, macOS & iOS: libmpv
	//   - Android: gpu
	Vo *string

	// Hwdec sets the --hwdec property (https://mpv.io/manual/stable/#options-hwdec)
	// on native backend.
	//
	// Default: Platform specific.
	//   - Windows, GNU/Linux, macOS & iOS: auto
	//   - Android: auto-safe
	Hwdec *string

	// Scale is the scale for the video output.
	// This may be used for performance reasons. Specifying this option will
	// cause Width & Height to be ignored.
	//
	// Default: 1.0
	Scale float64

	// Width is the fixed width for the video output.
	// This may be used for performance reasons.
	//
	// Default: nil
	Width *int

	// Height is the fixed height for the video output.
	// This may be used for performance reasons.
	//
	// Default: nil
	Height *int

	// EnableHardwareAcceleration is whether to enable hardware acceleration.
	//
	// DO NOT DISABLE THIS OPTION MEANINGLESSLY.
	// THE BATTERY WILL DRAIN, THE DEVICE MAY HEAT UP & CPU USAGE WILL BE HIGH.
	//
	// Default: true
	EnableHardwareAcceleration bool

	// AndroidAttachSurfaceAfterVideoParameters is whether to attach
	// android.view.Surface after video parameters are known.
	//
	// Default:
	//   - Vo == gpu : true
	//   - Vo != gpu : false
	AndroidAttachSurfaceAfterVideoParameters *bool
}

// NewVideoControllerConfiguration returns the configuration with the Dart
// constructor defaults (platform_video_controller.dart:117-125): scale 1.0,
// enableHardwareAcceleration true, everything else null.
func NewVideoControllerConfiguration() VideoControllerConfiguration {
	return VideoControllerConfiguration{
		Scale:                      1.0,
		EnableHardwareAcceleration: true,
	}
}

// VideoControllerConfigurationChanges holds the optional named parameters of
// copyWith; a nil field keeps the existing value.
type VideoControllerConfigurationChanges struct {
	Vo                                       *string
	Hwdec                                    *string
	Scale                                    *float64
	Width                                    *int
	Height                                   *int
	EnableHardwareAcceleration               *bool
	AndroidAttachSurfaceAfterVideoParameters *bool
}

// CopyWith returns a copy of this class with the given fields replaced by the
// new values (platform_video_controller.dart:127-148, `x ?? this.x`).
func (c VideoControllerConfiguration) CopyWith(ch VideoControllerConfigurationChanges) VideoControllerConfiguration {
	out := c
	if ch.Vo != nil {
		out.Vo = ch.Vo
	}
	if ch.Hwdec != nil {
		out.Hwdec = ch.Hwdec
	}
	if ch.Scale != nil {
		out.Scale = *ch.Scale
	}
	if ch.Width != nil {
		out.Width = ch.Width
	}
	if ch.Height != nil {
		out.Height = ch.Height
	}
	if ch.EnableHardwareAcceleration != nil {
		out.EnableHardwareAcceleration = *ch.EnableHardwareAcceleration
	}
	if ch.AndroidAttachSurfaceAfterVideoParameters != nil {
		out.AndroidAttachSurfaceAfterVideoParameters = ch.AndroidAttachSurfaceAfterVideoParameters
	}
	return out
}
