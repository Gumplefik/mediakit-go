//go:build darwin || windows

package videoout

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
	"github.com/Gumplefik/mediakit-go/video"
)

// failLimit is how many consecutive render failures end a path.
const failLimit = 3

// retryDelay is how soon a failed or skipped frame is drawn again: a paused
// video sends no new frame, so without it the picture would stay stale.
const retryDelay = 10 * time.Millisecond

// Output renders an mpv player's video into native frames. Its methods are
// safe for concurrent use.
//
// Three goroutines serve it:
//   - the render thread (an OS-thread-locked goroutine) owns the renderer
//     and makes every render API, graphics call. It never calls
//     libmpv's client API and never waits on another goroutine of videoout,
//     as mpv's render API requires;
//   - the control goroutine owns a weak mpv client of its own: it watches
//     video-out-params, sets mpv properties, and runs fallbacks and
//     shutdown. It may wait on the render thread;
//   - the notify goroutine calls OnFrame and OnPathChange.
type Output struct {
	h        libmpv.Handle
	c        libmpv.Handle // weak client; control goroutine only, wakeups via post
	opt      Options
	log      *slog.Logger
	nat      *natives
	logQueue *queuedHandler

	frames     *frames
	jobs       chan func() // to the render thread
	wake       chan struct{}
	renderDone chan struct{}

	// Render thread state.
	generation uint64 // render thread, except while serialized on control
	r          renderer
	fails      int
	// halted: the renderer failed failLimit times; the control goroutine
	// decides what follows.
	halted bool
	// force: draw even if mpv has no new frame (after a resize, a GPU
	// change, a failure or a skipped frame).
	force bool
	// After a renderer switch, wait for mpv to supply a frame before redrawing.
	waitFrame  bool
	traceStart time.Time // render thread only
	retry      <-chan time.Time

	jmu        sync.RWMutex // guards sending on jobs against closing it
	jobsClosed bool

	// Control goroutine state.
	saved       map[string]string // properties to restore on Close
	params      outParams
	applied     size
	controlDone chan struct{}

	cmu    sync.Mutex
	cLive  bool
	queue  []func()
	closed atomic.Bool

	smu           sync.Mutex
	fallback      error
	path          Path
	err           error
	fixW          int
	fixH          int
	resizePending bool

	notifier
	closeOnce sync.Once
}

type size struct{ w, h, rot int }

// outParams is what videoout reads of video-out-params.
type outParams struct{ dw, dh, rot int }

// Open starts rendering the video of h, an initialized mpv handle the host
// owns, with vo=libmpv. Load libmpv with video.LoadLibMPV first.
//
// Open sets mpv's hwdec (see Options.Hwdec), sets video-rotate=no on the SW
// path, and sets vid=auto if vid is no, as layer 1 does. Close restores
// hwdec and video-rotate.
func Open(h video.MPVHandle, opt Options) (*Output, error) {
	return open(h, opt, realNatives())
}

func open(h libmpv.Handle, opt Options, nat *natives) (_ *Output, err error) {
	if h == 0 {
		return nil, errors.New("videoout: nil mpv handle")
	}
	if err := loadNatives(); err != nil {
		return nil, err
	}
	log, logQueue := newLogQueue(opt.Logger)
	var opened bool
	defer func() {
		if !opened {
			logQueue.stop(false)
		}
	}()
	if rep, ok := libmpv.Loaded(); ok {
		log.Info("videoout: opening", "libmpv", rep.Path, "mode", opt.Mode)
	}
	if !hasVideoDecoders(h) {
		return nil, ErrNoVideo
	}

	o := &Output{
		h:           h,
		opt:         opt,
		log:         log,
		logQueue:    logQueue,
		nat:         nat,
		jobs:        make(chan func()),
		wake:        make(chan struct{}, 1),
		renderDone:  make(chan struct{}),
		saved:       map[string]string{},
		controlDone: make(chan struct{}),
		fixW:        max(opt.Width, 0),
		fixH:        max(opt.Height, 0),
	}
	o.frames = newFrames(nat)
	o.notifier.init(opt.OnFrame, opt.OnPathChange)

	o.c, err = h.CreateWeakClient("videoout")
	if err != nil {
		o.notifier.requestStop()
		o.notifier.wait()
		return nil, fmt.Errorf("videoout: %w", err)
	}
	o.cLive = true
	go o.renderLoop(o.renderDone)
	defer func() {
		if err != nil {
			o.do(o.closeRenderer)
			o.closeJobs()
			<-o.renderDone
			o.frames.clear()
			o.restore()
			o.destroyClient()
			o.notifier.requestStop()
			o.notifier.wait()
		}
	}()

	vid, _ := o.c.GetPropertyString("vid")
	var errHW, errSW error
	if opt.Mode != ModeSWOnly {
		errHW = o.start(PathHW)
	}
	if o.r == nil && opt.Mode != ModeHWOnly {
		if errHW != nil {
			log.Warn("videoout: HW path unavailable, using SW", "err", errHW)
		}
		errSW = o.start(PathSW)
	}
	if o.r == nil {
		return nil, fmt.Errorf("%w: %w", ErrNoRenderer, errors.Join(errHW, errSW))
	}
	if vid == "no" || vid == "" {
		vid = "auto"
	}
	if cur, _ := o.c.GetPropertyString("vid"); cur != vid {
		o.setProp("vid", vid)
	}
	if err := o.c.ObserveProperty(1, "video-out-params", libmpv.FormatNone); err != nil {
		return nil, fmt.Errorf("videoout: %w", err)
	}
	o.publishPath(o.r.path(), nil, errHW)
	if errHW != nil {
		o.notifyPath(PathSW, errHW)
	}
	o.activateRenderer()
	go o.controlLoop()
	opened = true
	return o, nil
}

// hasVideoDecoders reports whether libmpv can decode h264, as layer 1
// checks: media_kit's audio-only builds cannot.
func hasVideoDecoders(h libmpv.Handle) bool {
	var n libmpv.Node
	if h.GetPropertyNode("decoder-list", &n) < 0 {
		return true // unknown: let rendering decide
	}
	defer libmpv.FreeNodeContents(&n)
	if libmpv.Format(n.Format) != libmpv.FormatNodeArray {
		return true
	}
	l := n.List()
	for i := 0; i < int(l.Num); i++ {
		d := l.At(i)
		if libmpv.Format(d.Format) != libmpv.FormatNodeMap {
			continue
		}
		if v := d.List().Lookup("codec"); v != nil && libmpv.Format(v.Format) == libmpv.FormatString && v.String() == "h264" {
			return true
		}
	}
	return false
}

// ---- render thread ----

// renderLoop is the render thread.
func (o *Output) renderLoop(done chan struct{}) {
	runtime.LockOSThread()
	defer close(done)
	for {
		select {
		case f, ok := <-o.jobs:
			if !ok {
				return
			}
			f()
			continue
		case <-o.wake:
		case <-o.retry:
			o.retry = nil
			o.force = true
		}
		if o.r == nil || o.halted {
			continue
		}
		o.renderFrame()
	}
}

// renderFrame renders if mpv has a frame, or if retry fired.
func (o *Output) renderFrame() {
	if err := o.beginFrame(); err != nil {
		o.renderResult(err)
		return
	}
	defer o.endFrame()
	newFrame, err := o.r.update()
	if err == nil {
		if !newFrame && (o.waitFrame || !o.force) {
			return
		}
		o.waitFrame = false
		o.force = false
		err = o.r.render()
		if errors.Is(err, errUnsized) {
			if err = o.r.skip(); err == nil {
				return // nothing to show; the resize redraws
			}
		}
	}
	o.renderResult(err)
}

// Only a draw or an error supersedes an armed retry. Empty wakes leave it alone.
func (o *Output) renderResult(err error) {
	o.retry = nil
	switch {
	case err == nil:
		o.fails = 0
		if !o.traceStart.IsZero() {
			o.log.Info("videoout: first frame", "generation", o.generation, "elapsed", time.Since(o.traceStart))
			o.traceStart = time.Time{}
		}
		o.notifyFrame()
	case errors.Is(err, ErrClosed):
		return
	case errors.Is(err, errBusy):
		o.retry = time.After(retryDelay)
	default:
		o.fails++
		o.log.Warn("videoout: render failed", "path", o.r.path(), "consecutive", o.fails, "err", err)
		if o.fails < failLimit {
			o.retry = time.After(retryDelay)
			return
		}
		o.halted = true
		p := o.r.path()
		generation := o.generation
		go o.post(func() {
			if generation == o.generation {
				o.pathFailed(p, err)
			}
		})
	}
}

// do runs f on the render thread and waits for it; false if the render
// thread has ended. Never call it from the render thread.
func (o *Output) do(f func()) bool {
	o.jmu.RLock()
	defer o.jmu.RUnlock()
	if o.jobsClosed {
		return false
	}
	done := make(chan struct{})
	o.jobs <- func() { defer close(done); f() }
	<-done
	return true
}

// closeJobs ends the render thread.
func (o *Output) closeJobs() {
	o.jmu.Lock()
	defer o.jmu.Unlock()
	if !o.jobsClosed {
		o.jobsClosed = true
		close(o.jobs)
	}
}

// redraw makes the render thread draw the current frame again. Render
// thread.
func (o *Output) redraw() {
	o.force = true
	o.update()
}

// update is mpv's render update callback, on an mpv thread.
func (o *Output) update() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// closeRenderer frees the renderer. Render thread.
func (o *Output) closeRenderer() {
	o.retry = nil
	if o.r != nil {
		o.r.close()
		o.r = nil
	}
}

// ---- control ----

// start prepares a candidate without rendering or announcing it. Control
// goroutine (or Open, before it starts).
func (o *Output) start(p Path) error {
	hwdec := o.opt.Hwdec
	if hwdec == "" {
		hwdec = defaultHWDec(p)
	}
	o.setProp("hwdec", hwdec)
	if p == PathSW {
		// mpv's software renderer cannot rotate (mpv 0.36 aborts trying);
		// the renderer rotates instead.
		o.setProp("video-rotate", "no")
	}
	var err error
	o.do(func() { o.generation++; err = o.createRenderer(p) })
	if err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	o.applied = size{}
	if err := o.resize(p); err != nil {
		o.do(o.closeRenderer)
		return fmt.Errorf("%s: %w", p, err)
	}
	return nil
}

func (o *Output) activateRenderer() {
	sized := o.applied != (size{})
	o.do(func() {
		o.halted = false
		o.force = sized
		o.update()
	})
}

// setProp sets an mpv property, saving its first value for restore.
func (o *Output) setProp(name, value string) {
	if _, ok := o.saved[name]; !ok && name != "vid" {
		v, err := o.c.GetPropertyString(name)
		if err == nil {
			o.saved[name] = v
		}
	}
	if err := o.c.SetPropertyString(name, value); err != nil {
		o.log.Warn("videoout: setting an mpv property failed", "name", name, "value", value, "err", err)
	}
}

// restore puts back the properties setProp changed.
func (o *Output) restore() {
	for k, v := range o.saved {
		o.c.SetPropertyString(k, v)
	}
	o.saved = map[string]string{}
}

// post queues f for the control goroutine. Safe from any goroutine but the
// render thread (which uses go o.post).
func (o *Output) post(f func()) {
	o.cmu.Lock()
	defer o.cmu.Unlock()
	if !o.cLive {
		return
	}
	o.queue = append(o.queue, f)
	o.c.Wakeup()
}

func (o *Output) destroyClient() {
	o.cmu.Lock()
	defer o.cmu.Unlock()
	if o.cLive {
		o.c.Destroy()
		o.cLive = false
	}
}

// controlLoop is the control goroutine.
func (o *Output) controlLoop() {
	defer close(o.controlDone)
	for {
		ev := o.c.WaitEvent(-1)
		switch ev.ID {
		case libmpv.EventShutdown:
			// The host destroyed mpv. The render context must go before
			// mpv finishes, and the weak client with it.
			o.log.Info("videoout: mpv is shutting down; releasing the renderer")
			o.do(o.closeRenderer)
			o.fail(ErrShutdown)
			o.destroyClient()
			return
		case libmpv.EventPropertyChange:
			if ev.ReplyUserdata == 1 {
				o.readParams()
				o.applySize()
			}
		}
		o.cmu.Lock()
		q := o.queue
		o.queue = nil
		stop := o.closed.Load()
		o.cmu.Unlock()
		for _, f := range q {
			f()
		}
		if stop {
			o.do(o.closeRenderer)
			o.restore()
			o.destroyClient()
			return
		}
	}
}

// readParams reads video-out-params at once (its notifications arrive
// half-updated) and, on the SW path, the file's rotation.
func (o *Output) readParams() {
	var n libmpv.Node
	var p outParams
	if o.c.GetPropertyNode("video-out-params", &n) >= 0 {
		if libmpv.Format(n.Format) == libmpv.FormatNodeMap {
			l := n.List()
			get := func(k string) int {
				if v := l.Lookup(k); v != nil && libmpv.Format(v.Format) == libmpv.FormatInt64 {
					return int(v.Int64())
				}
				return 0
			}
			p = outParams{dw: get("dw"), dh: get("dh"), rot: get("rotate")}
		}
		libmpv.FreeNodeContents(&n)
	}
	if o.Path() == PathSW {
		d, _ := o.c.GetInt64("current-tracks/video/demux-rotation")
		p.rot = int(d)
	}
	p.rot = normRotation(int64(p.rot))
	o.params = p
}

// applySize resizes the renderer to the size the parameters and options
// ask for, if it changed.
func (o *Output) applySize() {
	p := o.Path()
	if p == PathNone {
		return
	}
	if err := o.resize(p); err != nil {
		o.pathFailed(p, err)
	}
}

func (o *Output) resize(path Path) error {
	p := o.params
	o.smu.Lock()
	fixW, fixH := o.fixW, o.fixH
	o.smu.Unlock()
	w, h := p.dw, p.dh
	if p.rot == 90 || p.rot == 270 {
		w, h = h, w
	}
	if fixW > 0 {
		w = fixW
	}
	if fixH > 0 {
		h = fixH
	}
	// Without the video's size only a fully fixed size can be used.
	if (p.dw <= 0 || p.dh <= 0) && (fixW <= 0 || fixH <= 0) {
		return nil
	}
	s := size{w, h, 0}
	if path == PathSW {
		s.rot = p.rot // the HW path's OpenGL renderer rotates itself
	}
	if s == o.applied {
		return nil
	}
	var err error
	o.do(func() {
		if o.r == nil {
			err = errors.New("no renderer")
			return
		}
		if err = o.r.resize(s.w, s.h, s.rot); err == nil {
			o.redraw() // the current frame at the new size
		}
	})
	if err != nil {
		// Buffers of this size cannot be made on this path: no frame
		// can be drawn, so the path has failed.
		o.log.Warn("videoout: resize failed", "width", s.w, "height", s.h, "err", err)
		return fmt.Errorf("resizing to %dx%d: %w", s.w, s.h, err)
	}
	o.applied = s
	return nil
}

// pathFailed handles a renderer that failed failLimit times in a row:
// the HW path falls back to SW (unless ModeHWOnly), anything else fails.
func (o *Output) pathFailed(p Path, cause error) {
	if o.Path() != p {
		return
	}
	if p != PathHW || o.opt.Mode == ModeHWOnly {
		o.do(o.closeRenderer)
		o.fail(fmt.Errorf("%w: %s: %w", ErrNoRenderer, p, cause))
		return
	}
	o.log.Warn("videoout: HW path failed, falling back to SW", "err", cause)
	o.replaceRenderer(PathSW, fmt.Errorf("hw: %w", cause))
}

// replaceRenderer runs on the control goroutine. A video track must be
// detached before destroying its active render context. The old frame may
// still be leased, but a new GPU must not see that frame as its own.
func (o *Output) replaceRenderer(target Path, cause error) error {
	started := time.Now()
	mark := func(stage string) {
		if o.opt.Logger != nil {
			o.log.Info("videoout: rebind", "stage", stage, "target", target, "luid", o.opt.GPURegistryID, "elapsed", time.Since(started))
		}
	}
	// The software path applies the file's rotation itself. Read it while
	// the old track is still selected, before sizing the SW candidate.
	if rotation, err := o.c.GetInt64("current-tracks/video/demux-rotation"); err == nil {
		o.params.rot = normRotation(rotation)
	}
	// Detach the video track before freeing an active context. Otherwise mpv
	// treats the lost video output as a track error and can unload the file.
	vid, err := o.c.GetPropertyString("vid")
	if err == nil {
		err = o.c.SetPropertyString("vid", "no")
	}
	mark("detached")
	o.do(func() {
		o.closeRenderer()
		if runtime.GOOS == "windows" {
			o.frames.clear()
		}
		o.waitFrame = true
		if o.opt.Logger != nil {
			o.traceStart = started
		}
	})
	if err != nil {
		o.fail(fmt.Errorf("%w: detaching video: %w", ErrNoRenderer, errors.Join(cause, err)))
		return o.Err()
	}
	mark("released")
	previous := o.Path()
	if target == PathHW {
		if orig, ok := o.saved["video-rotate"]; ok {
			o.setProp("video-rotate", orig)
		}
	}
	err = o.start(target)
	if err != nil && target == PathHW && o.opt.Mode == ModeAuto {
		cause = err
		target = PathSW
		err = o.start(target)
	}
	if err != nil {
		// The track stays detached: selecting it with no render context
		// makes mpv unload the file, and the host may want to keep playing
		// it through an output of its own.
		o.log.Warn("videoout: video track left detached", "vid", vid)
		o.fail(fmt.Errorf("%w: %w", ErrNoRenderer, errors.Join(cause, err)))
		return o.Err()
	}
	mark("created")
	if vid != "" && vid != "no" {
		if err := o.c.SetPropertyString("vid", vid); err != nil {
			o.do(o.closeRenderer)
			o.fail(fmt.Errorf("%w: reattaching video: %w", ErrNoRenderer, errors.Join(cause, err)))
			return o.Err()
		}
		if runtime.GOOS == "windows" {
			o.resyncPausedAudio()
		}
	}

	mark("attached")
	o.publishPath(target, nil, cause)
	if previous != target || cause != nil {
		o.notifyPath(target, cause)
	}
	o.activateRenderer()
	return nil
}

// A video-only track change leaves the paused audio queue at its old
// clock. Ask mpv to align both tracks at the current position before
// resuming. A relative seek avoids restoring a stale pre-switch position.
func (o *Output) resyncPausedAudio() {
	if paused, _ := o.c.GetFlag("pause"); !paused {
		return
	}
	if aid, err := o.c.GetInt64("aid"); err != nil || aid <= 0 {
		return
	}
	if seekable, _ := o.c.GetFlag("seekable"); !seekable {
		return
	}
	if eof, err := o.c.GetFlag("eof-reached"); err != nil || eof {
		return
	}
	if err := o.c.Command("seek", "0", "relative+exact"); err != nil {
		o.log.Warn("videoout: paused track resync failed", "err", err)
	}
}

// fail puts the Output in the failed state.
func (o *Output) fail(err error) {
	o.log.Error("videoout: no renderer left", "err", err)
	o.setPath(PathNone, err)
	o.notifyPath(PathNone, err)
}

func (o *Output) setPath(p Path, err error) { o.publishPath(p, err, nil) }

// RenderStatus snapshots the active path and fallback cause. Close preserves
// the final cause even though the path becomes PathNone.
func (o *Output) RenderStatus() (Path, error) {
	o.smu.Lock()
	defer o.smu.Unlock()
	return o.path, o.fallback
}

func (o *Output) publishPath(p Path, err, cause error) {

	o.smu.Lock()
	o.path, o.err, o.fallback = p, err, cause
	o.smu.Unlock()
}

// ---- public ----

// Path returns the renderer in use; PathNone after a failure or Close.
func (o *Output) Path() Path {
	o.smu.Lock()
	defer o.smu.Unlock()
	return o.path
}

// Err returns why the Output has no renderer, or nil.
func (o *Output) Err() error {
	o.smu.Lock()
	defer o.smu.Unlock()
	return o.err
}

// Size returns the dimensions of the latest published frame, or 0 x 0 if
// no frame is available.
func (o *Output) Size() (w, h int) { return o.frames.size() }

// Frames returns how many frames have been published so far. OnFrame calls
// that would queue up are merged, so this counts the frames themselves.
func (o *Output) Frames() uint64 { return o.frames.count() }

// SetSize fixes the output size, as Options.Width and Height do; zero
// follows the video. It applies asynchronously.
func (o *Output) SetSize(w, h int) {
	o.smu.Lock()
	o.fixW, o.fixH = max(w, 0), max(h, 0)
	if o.resizePending {
		o.smu.Unlock()
		return
	}
	o.resizePending = true
	o.smu.Unlock()
	o.post(func() {
		// Allow another request while this resize is in progress.
		o.smu.Lock()
		o.resizePending = false
		o.smu.Unlock()
		o.applySize()
	})
}

// Close stops rendering and releases everything; afterwards the host may
// destroy mpv (Options.TerminateOnClose does it here). Frames the host
// still holds stay valid. Close may be called more than once, concurrently,
// and from OnFrame or OnPathChange.
func (o *Output) Close() error {
	o.closeOnce.Do(func() {
		o.cmu.Lock()
		o.closed.Store(true)
		live := o.cLive
		if live {
			o.c.Wakeup()
		}
		o.cmu.Unlock()
		<-o.controlDone
		o.closeJobs()
		<-o.renderDone
		// Keep the last fallback available for post-close diagnostics.
		o.smu.Lock()
		o.path, o.err = PathNone, ErrClosed
		o.smu.Unlock()
		o.notifier.requestStop()
		o.frames.clear()
		if o.opt.TerminateOnClose {
			o.h.TerminateDestroy()
		}
		o.logQueue.stop(true)
	})
	// An external closer must not hold closeOnce while joining a callback
	// that might itself be trying to Close.
	o.notifier.wait()
	return nil
}

// ---- notify goroutine ----

// notifier runs OnFrame and OnPathChange on a goroutine of its own,
// merging frame notifications that would queue up.
type notifier struct {
	onFrame func()
	onPath  func(Path, error)
	sig     chan struct{}
	quit    chan struct{}
	done    chan struct{}
	gid     atomic.Uint64

	nmu   sync.Mutex
	frame bool
	paths []pathEvent
}

type pathEvent struct {
	p   Path
	err error
}

func (n *notifier) init(onFrame func(), onPath func(Path, error)) {
	n.onFrame, n.onPath = onFrame, onPath
	n.sig = make(chan struct{}, 1)
	n.quit = make(chan struct{})
	n.done = make(chan struct{})
	go n.loop()
}

func (n *notifier) notifyFrame() {
	if n.onFrame == nil {
		return
	}
	n.nmu.Lock()
	n.frame = true
	n.nmu.Unlock()
	n.signal()
}

func (n *notifier) notifyPath(p Path, err error) {
	if n.onPath == nil {
		return
	}
	n.nmu.Lock()
	n.paths = append(n.paths, pathEvent{p, err})
	n.nmu.Unlock()
	n.signal()
}

func (n *notifier) signal() {
	select {
	case n.sig <- struct{}{}:
	default:
	}
}

func (n *notifier) loop() {
	defer close(n.done)
	n.gid.Store(goid())
	for {
		select {
		case <-n.quit:
			return
		case <-n.sig:
		}
		n.nmu.Lock()
		paths, frame := n.paths, n.frame
		n.paths, n.frame = nil, false
		n.nmu.Unlock()
		for _, e := range paths {
			select {
			case <-n.quit:
				return
			default:
			}
			n.onPath(e.p, e.err)
		}
		if frame {
			select {
			case <-n.quit:
				return
			default:
			}
			n.onFrame()
		}
	}
}

// requestStop is called once, by Close or by a failed Open.
func (n *notifier) requestStop() { close(n.quit) }

// wait joins the notifier unless Close was called from its own callback.
func (n *notifier) wait() {
	if goid() != n.gid.Load() {
		<-n.done
	}
}

// goid returns the current goroutine's ID, from its stack header
// "goroutine N [".
func goid() uint64 {
	var buf [64]byte
	b := buf[:runtime.Stack(buf[:], false)]
	b = bytes.TrimPrefix(b, []byte("goroutine "))
	if i := bytes.IndexByte(b, ' '); i > 0 {
		id, _ := strconv.ParseUint(string(b[:i]), 10, 64)
		return id
	}
	return 0
}
