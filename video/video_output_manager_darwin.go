// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/VideoOutputManager.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

// VideoOutputManager ports VideoOutputManager (VideoOutputManager.swift:7-56)
// and the VideoOutputManager.* handlers of MediaKitVideoPlugin
// (MediaKitVideoPlugin.swift:69-143). Its methods must be called on main.
type VideoOutputManager struct {
	registry TextureRegistry
	// videoOutputs is not locked, as upstream: only main touches it.
	videoOutputs map[int64]*VideoOutput

	// port: DispatchQueue.main, which Swift reaches as a global.
	main Dispatcher
	// port: channel.invokeMethod("VideoOutput.Resize", ...).
	onResize ResizeFunc
}

// NewVideoOutputManager ports init(registry:) (VideoOutputManager.swift:11-13).
func NewVideoOutputManager(reg TextureRegistry, main Dispatcher, onResize ResizeFunc) *VideoOutputManager {
	return &VideoOutputManager{
		registry:     reg,
		videoOutputs: map[int64]*VideoOutput{},
		main:         main,
		onResize:     onResize,
	}
}

func (m *VideoOutputManager) dispatcher() Dispatcher { return m.main }

// Create ports create(handle:configuration:textureUpdateCallback:)
// (VideoOutputManager.swift:15-28), called from handleCreateMethodCall
// (MediaKitVideoPlugin.swift:69-102). Must be called on main.
//
// An existing VideoOutput for handle is replaced and released.
func (m *VideoOutputManager) Create(handle int64, cfg VideoOutputConfiguration) {
	m.start(handle, cfg)
}

// port: keep the initialization result for the controller and drop a failed output.
func (m *VideoOutputManager) start(handle int64, cfg VideoOutputConfiguration) func() error {
	videoOutput := newVideoOutput(
		handle,
		cfg,
		m.registry,
		m.main,
		m.onResize,
		func(failed *VideoOutput) {
			m.main.Sync(func() {
				if m.videoOutputs[handle] == failed {
					m.Dispose(handle)
				}
			})
		},
	)

	old := m.videoOutputs[handle]
	m.videoOutputs[handle] = videoOutput
	// port: ARC; the map drops its reference to the replaced VideoOutput,
	// whose deinit runs once no job holds it.
	if old != nil {
		old.Release()
	}
	return videoOutput.waitUntilInitialized
}

// SetSize ports setSize(handle:width:height:) (VideoOutputManager.swift:30-44),
// called from handleSetSizeMethodCall (MediaKitVideoPlugin.swift:104-126). A
// nil width or height is Int64(str) failing. Must be called on main.
func (m *VideoOutputManager) SetSize(handle int64, width, height *int64) {
	videoOutput := m.videoOutputs[handle]
	if videoOutput == nil {
		return
	}

	videoOutput.SetSize(
		width,
		height,
	)
}

// Dispose ports destroy(handle:) (VideoOutputManager.swift:46-55), called from
// handleDisposeMethodCall (MediaKitVideoPlugin.swift:128-143). Must be called
// on main.
//
// The texture closes asynchronously, after the last job holding the
// VideoOutput and after main has run the Unregister; main must keep running
// until then. mpv_terminate_destroy on the handle is safe only after the
// texture has closed (mpv aborts otherwise). Upstream relies on Dart waiting
// 5 s between VideoOutputManager.Dispose and disposing the player.
func (m *VideoOutputManager) Dispose(handle int64) {
	videoOutput := m.videoOutputs[handle]
	if videoOutput == nil {
		return
	}

	delete(m.videoOutputs, handle)
	// port: ARC; the map drops its reference, and the deinit runs once no
	// job holds the VideoOutput.
	videoOutput.Release()
}
