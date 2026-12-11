// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/lib/src/video_controller/native_video_controller/real.dart, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package video

import (
	"errors"
	"log"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/Gumplefik/mediakit-go/internal/exitctl"
	"github.com/Gumplefik/mediakit-go/internal/geom"
	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

// videoOutputManager is what NativeVideoController calls on the native side
// through the method channel.
//
// port: test seam; *VideoOutputManager is the only production
// implementation, tests use a fake.
type videoOutputManager interface {
	dispatcher() Dispatcher
	start(handle int64, cfg VideoOutputConfiguration) func() error
	SetSize(handle int64, width, height *int64)
	Dispose(handle int64)
}

// setPropertyStringHook is mpv_set_property_string.
//
// port: test seam; tests swap it to record the order of the sets.
var setPropertyStringHook = libmpv.Handle.SetPropertyStringRaw

// nativeVideoControllers is _controllers (real.dart:252-254): the currently
// created NativeVideoControllers. This is used to notify about updated
// texture IDs & rects through OnVideoOutputResize.
//
// port: Dart's isolate is single-threaded; the mutex guards the map only.
var (
	nativeVideoControllersMu sync.Mutex
	nativeVideoControllers   = map[int64]*NativeVideoController{}
)

// rect is Flutter's Rect.
type rect struct{ left, top, width, height float64 }

// NativeVideoController ports NativeVideoController (real.dart:18-299), the
// PlatformVideoController implementation based on native code used on
// Windows, GNU/Linux, macOS and iOS, with the fields of
// PlatformVideoController (platform_video_controller.dart:24-68).
//
// port: Dart's Player is replaced by the mpv handle; the Player's videoParams
// stream by OnVideoParams; player.platform.release by the caller invoking
// Dispose; the method channel by direct calls on the manager's dispatcher.
type NativeVideoController struct {
	handle        libmpv.Handle
	configuration VideoControllerConfiguration
	manager       videoOutputManager

	// port: concurrent Go callers share the creation result for this handle.
	creation exitctl.Initialization

	// port: the dispatcher orders size changes like Dart's isolate. mu
	// also protects fields read by goroutines outside the dispatcher.
	mu sync.Mutex
	// width and height are the fixed size of the video output
	// (real.dart:38-42).
	width, height *int
	// videoParamsWidth and videoParamsHeight are the size of the video from
	// VideoParams (real.dart:44-48).
	videoParamsWidth, videoParamsHeight *int
	// id is the texture ID of the video output (ValueNotifier<int?>,
	// platform_video_controller.dart:31-32); nil is null.
	id *int64
	// rect is the rect of the video output (ValueNotifier<Rect?>,
	// platform_video_controller.dart:34-35); nil is null.
	rect *rect
	// idListeners are the listeners of id.
	idListeners     map[int]func()
	nextListenerKey int

	// waitUntilFirstFrameRendered is waitUntilFirstFrameRenderedCompleter
	// (platform_video_controller.dart:54-61); closed is completed.
	waitUntilFirstFrameRendered          chan struct{}
	waitUntilFirstFrameRenderedCompleted bool

	// videoParamsSubscriptionCancelled is videoParamsSubscription?.cancel()
	// having run (real.dart:66-67).
	videoParamsSubscriptionCancelled atomic.Bool
}

// newNativeVideoController ports the private constructor
// NativeVideoController._ (real.dart:69-111). The videoParams listener is
// OnVideoParams.
func newNativeVideoController(handle libmpv.Handle, configuration VideoControllerConfiguration, manager videoOutputManager) *NativeVideoController {
	return &NativeVideoController{
		handle:                      handle,
		configuration:               configuration,
		manager:                     manager,
		creation:                    exitctl.NewInitialization(),
		width:                       configuration.Width,
		height:                      configuration.Height,
		idListeners:                 map[int]func(){},
		waitUntilFirstFrameRendered: make(chan struct{}),
	}
}

// setProperty ports setProperty (real.dart:55-57), which calls
// NativePlayer.setProperty(key, value, waitForInitialization: false): a
// synchronous mpv_set_property_string whose return value is ignored.
func (c *NativeVideoController) setProperty(key, value string) {
	setPropertyStringHook(c.handle, key, value)
}

// setProperties ports setProperties (real.dart:59-64).
//
// port: Dart passes a map literal, whose iteration order is insertion order;
// keys and values come as parallel pairs here.
func (c *NativeVideoController) setProperties(properties [][2]string) {
	// ORDER IS IMPORTANT.
	for _, entry := range properties {
		c.setProperty(entry[0], entry[1])
	}
}

// CreateNativeVideoController ports NativeVideoController.create
// (real.dart:113-195).
//
// It blocks until the first OnVideoOutputResize for h sets the id, as Dart
// awaits a completer: it must not be called on m's main Dispatcher, which
// delivers that resize. If a custom exit handler keeps the process alive,
// initialization failures are returned as errors. The vo, hwdec and vid
// properties already set on h are left as they are (upstream exits the
// process instead); the caller restores them if it keeps using the player.
// On platforms whose
// VideoOutputManager is not ported yet no resize ever comes.
func CreateNativeVideoController(h MPVHandle, cfg VideoControllerConfiguration, m *VideoOutputManager) (*NativeVideoController, error) {
	return createNativeVideoController(h, cfg, m)
}

func createNativeVideoController(h libmpv.Handle, configuration VideoControllerConfiguration, m videoOutputManager) (*NativeVideoController, error) {
	// Update configuration to have default values.
	vo, hwdec := "libmpv", "auto"
	if configuration.Vo != nil {
		vo = *configuration.Vo
	}
	if configuration.Hwdec != nil {
		hwdec = *configuration.Hwdec
	}
	configuration = configuration.CopyWith(VideoControllerConfigurationChanges{
		Vo:    &vo,
		Hwdec: &hwdec,
	})
	configuration.Width = geom.CopyDimension(configuration.Width)
	configuration.Height = geom.CopyDimension(configuration.Height)

	// Retrieve the native handle of the Player.
	handle := int64(h)
	// Return the existing VideoController if it's already created.
	nativeVideoControllersMu.Lock()
	existing, ok := nativeVideoControllers[handle]
	nativeVideoControllersMu.Unlock()
	if ok {
		return existing.waitForCreation()
	}

	// In case no video-decoders are found, this means media_kit_libs_***_audio is being used.
	// Thus, --vid=no is required to prevent libmpv from trying to decode video (otherwise bad things may happen).
	//
	// Search for common H264 decoder to check if video support is available.
	decoders := queryDecodersHook(handle)
	if _, ok := decoders["h264"]; !ok {
		return nil, errors.New(
			"[VideoController] is not available." +
				" " +
				"Please use media_kit_libs_***_video instead of media_kit_libs_***_audio.",
		)
	}

	// Creation:
	controller := newNativeVideoController(
		h,
		configuration,
		m,
	)

	// port: player.platform?.release.add(controller._dispose): the caller
	// invokes Dispose when it disposes the player.

	// Store the NativeVideoController in the nativeVideoControllers.
	nativeVideoControllersMu.Lock()
	if existing := nativeVideoControllers[handle]; existing != nil {
		nativeVideoControllersMu.Unlock()
		return existing.waitForCreation()
	}
	nativeVideoControllers[handle] = controller
	nativeVideoControllersMu.Unlock()

	controller.setProperties(
		[][2]string{
			{"vo", *configuration.Vo},
			{"hwdec", *configuration.Hwdec},
			{"vid", "auto"},
		},
	)

	// Wait until first texture ID is received.
	// We are not waiting on the native-side itself because it will block the UI thread.
	//
	// port: the Completer<void> is a channel; complete() is a non-blocking
	// send (Dart would report a second complete() as an error from the
	// listener, here it is dropped).
	completer := make(chan struct{}, 1)
	listener := func() {
		controller.mu.Lock()
		value := controller.id
		controller.mu.Unlock()
		if value != nil {
			log.Printf("NativeVideoController: Texture ID: %d", *value)
			select {
			case completer <- struct{}{}:
			default:
			}
		}
	}

	listenerID := controller.addIDListener(listener)

	// port: invokeMethod('VideoOutputManager.Create', ...) is a synchronous
	// call on main. The configuration goes through the same strings as the
	// channel: width/height.toString() ("null" for null), parsed by
	// VideoOutputConfiguration.fromDict; the handle string's Int64(str)! is
	// the handle itself.
	var waitForInitialization func() error
	m.dispatcher().Sync(func() {
		waitForInitialization = m.start(
			handle,
			ParseVideoOutputConfiguration(map[string]any{
				"width":                      dartIntToString(configuration.Width),
				"height":                     dartIntToString(configuration.Height),
				"enableHardwareAcceleration": configuration.EnableHardwareAcceleration,
			}),
		)
	})

	if waitForInitialization != nil {
		if err := waitForInitialization(); err != nil {
			controller.removeIDListener(listenerID)
			nativeVideoControllersMu.Lock()
			delete(nativeVideoControllers, handle)
			nativeVideoControllersMu.Unlock()
			controller.creation.Finish(err)
			return nil, err
		}
	}
	<-completer
	controller.removeIDListener(listenerID)

	// Return the VideoController.
	controller.creation.Finish(nil)
	return controller, nil
}

func (c *NativeVideoController) waitForCreation() (*NativeVideoController, error) {
	if err := c.creation.Wait(); err != nil {
		return nil, err
	}
	return c, nil
}

// OnVideoParams ports the player.stream.videoParams listener
// (real.dart:75-110) for an event with dw, dh and rotate.
//
// port: dw/dh of 0 stand for 0 and null alike; rotate cannot be null here
// (Dart takes the swapped branch for a null rotate).
//
// OnVideoParams blocks on the main Dispatcher. It must not be called from
// main, nor from code that main waits on.
func (c *NativeVideoController) OnVideoParams(dw, dh, rotate int64) {
	if dw == 0 || dh == 0 {
		return
	}

	var width, height int
	if rotate == 0 || rotate == 180 {
		width = int(dw)
		height = int(dh)
	} else {
		// width & height are swapped for 90 or 270 degrees rotation.
		width = int(dh)
		height = int(dw)
	}

	c.manager.dispatcher().Sync(func() {
		// port: a cancelled subscription delivers no more events.
		if c.videoParamsSubscriptionCancelled.Load() {
			return
		}
		c.mu.Lock()
		if c.videoParamsWidth != nil && *c.videoParamsWidth == width &&
			c.videoParamsHeight != nil && *c.videoParamsHeight == height {
			c.mu.Unlock()
			return
		}

		c.videoParamsWidth = &width
		c.videoParamsHeight = &height
		c.mu.Unlock()
		c.setSizeOnDispatcher(strconv.Itoa(width), strconv.Itoa(height))
	})
}

// SetSize ports setSize (real.dart:197-236): sets the required size of the
// video output. This may yield substantial performance improvements if a
// small width & height is specified.
//
// Remember:
//   - "Premature optimization is the root of all evil"
//   - "With great power comes great responsibility"
//
// port: the dispatcher orders SetSize with video-parameter events, matching
// the ordering of Dart's isolate. Call from outside the dispatcher unless
// it supports inline Sync.
func (c *NativeVideoController) SetSize(width, height *int) {
	width, height = geom.CopyDimension(width), geom.CopyDimension(height)
	c.manager.dispatcher().Sync(func() {
		c.mu.Lock()
		if dartIntEqual(c.width, width) && dartIntEqual(c.height, height) {
			c.mu.Unlock()
			return
		}

		var w, h string
		if width != nil && height != nil {
			c.width, c.height = width, height
			w, h = strconv.Itoa(*width), strconv.Itoa(*height)
		} else {
			c.width, c.height = nil, nil
			w, h = dartIntToString(c.videoParamsWidth), dartIntToString(c.videoParamsHeight)
		}
		c.mu.Unlock()
		c.setSizeOnDispatcher(w, h)
	})
}

// setSizeOnDispatcher is invokeMethod('VideoOutputManager.SetSize', ...).
// The native side parses the strings with Int64(str), nil for "null".
func (c *NativeVideoController) setSizeOnDispatcher(width, height string) {
	c.manager.SetSize(int64(c.handle), parseInt64(width), parseInt64(height))
}

// Dispose ports _dispose (real.dart:238-250): disposes the instance and
// releases allocated resources back to the system.
//
// port: Dart registers _dispose with player.platform.release; the caller
// invokes Dispose when it disposes the player.
func (c *NativeVideoController) Dispose() {
	// port: super.dispose() disposes the id and rect ValueNotifiers, which
	// drops their listeners.
	c.mu.Lock()
	c.idListeners = map[int]func(){}
	c.mu.Unlock()
	c.videoParamsSubscriptionCancelled.Store(true)
	handle := int64(c.handle)
	nativeVideoControllersMu.Lock()
	delete(nativeVideoControllers, handle)
	nativeVideoControllersMu.Unlock()
	// port: invokeMethod('VideoOutputManager.Dispose', ...) is a synchronous
	// call on main.
	m := c.manager
	m.dispatcher().Sync(func() {
		m.Dispose(handle)
	})
}

// OnVideoOutputResize ports the method-call handler for
// 'VideoOutput.Resize' (real.dart:256-298): it notifies about the updated
// texture ID & rect. Pass it as the VideoOutputManager's ResizeFunc.
func OnVideoOutputResize(handle, id int64, width, height float64) {
	log.Printf("VideoOutput.Resize")
	// port: call.arguments.toString(); the Swift dictionary's key order is
	// unspecified, this prints the keys in the order the Swift source lists
	// them.
	log.Printf("{handle: %d, id: %d, rect: {top: 0, left: 0, width: %s, height: %s}}",
		handle, id, geom.CGFloatDescription(width), geom.CGFloatDescription(height))

	// Notify about updated texture ID & rect.
	// port: Swift sends left and top as 0; `* 1.0` is a no-op on float64.
	r := rect{
		left:   0,
		top:    0,
		width:  width,
		height: height,
	}
	nativeVideoControllersMu.Lock()
	controller := nativeVideoControllers[handle]
	nativeVideoControllersMu.Unlock()
	if controller == nil {
		return
	}
	controller.setRect(r)
	controller.setID(id)
	// Notify about the first frame being rendered.
	if r.width > 0 && r.height > 0 {
		controller.mu.Lock()
		if !controller.waitUntilFirstFrameRenderedCompleted {
			controller.waitUntilFirstFrameRenderedCompleted = true
			close(controller.waitUntilFirstFrameRendered)
		}
		controller.mu.Unlock()
	}
}

// ID returns the texture ID of the video output, registered with the host by
// the native implementation; 0 while it is null.
func (c *NativeVideoController) ID() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id == nil {
		return 0
	}
	return *c.id
}

// Rect returns the width and height of the video output's rect, received from
// the native implementation; 0x0 while it is null.
func (c *NativeVideoController) Rect() (width, height float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rect == nil {
		return 0, 0
	}
	return c.rect.width, c.rect.height
}

// WaitUntilFirstFrameRendered is closed when the first video frame has been
// rendered (platform_video_controller.dart:54-56).
func (c *NativeVideoController) WaitUntilFirstFrameRendered() <-chan struct{} {
	return c.waitUntilFirstFrameRendered
}

// setRect is rect.value = r. Nothing listens to rect in this port.
func (c *NativeVideoController) setRect(r rect) {
	c.mu.Lock()
	c.rect = &r
	c.mu.Unlock()
}

// setID is id.value = v: ValueNotifier notifies its listeners only when the
// value changes.
func (c *NativeVideoController) setID(v int64) {
	c.mu.Lock()
	if c.id != nil && *c.id == v {
		c.mu.Unlock()
		return
	}
	c.id = &v
	listeners := make([]func(), 0, len(c.idListeners))
	for _, l := range c.idListeners {
		listeners = append(listeners, l)
	}
	c.mu.Unlock()
	for _, l := range listeners {
		l()
	}
}

// addIDListener is id.addListener; it returns a key for removeIDListener.
func (c *NativeVideoController) addIDListener(l func()) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextListenerKey++
	c.idListeners[c.nextListenerKey] = l
	return c.nextListenerKey
}

// removeIDListener is id.removeListener.
func (c *NativeVideoController) removeIDListener(key int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.idListeners, key)
}

// dartIntToString is Dart's int?.toString(): "null" for null.
func dartIntToString(v *int) string {
	if v == nil {
		return "null"
	}
	return strconv.Itoa(*v)
}

// dartIntEqual is == on two int? values.
func dartIntEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
