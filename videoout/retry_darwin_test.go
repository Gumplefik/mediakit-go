package videoout

import "testing"

type retryRenderer struct {
	renderer
	updates  chan struct{}
	entered  chan struct{}
	resume   chan struct{}
	retried  chan struct{}
	attempts int
}

func (r *retryRenderer) update() (bool, error) {
	select {
	case r.updates <- struct{}{}:
	default:
	}
	return false, nil
}

func (r *retryRenderer) render() error {
	r.attempts++
	if r.attempts == 1 {
		close(r.entered)
		<-r.resume
		return errBusy
	}
	close(r.retried)
	return nil
}

func TestRenderRetrySurvivesWakeWithoutFrame(t *testing.T) {
	r := &retryRenderer{
		updates: make(chan struct{}, 1),
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		retried: make(chan struct{}),
	}
	o := &Output{r: r, force: true, jobs: make(chan func()), wake: make(chan struct{}, 1)}
	done := make(chan struct{})
	go o.renderLoop(done)
	defer func() { o.closeJobs(); <-done }()
	o.update()
	awaitSignal(t, r.entered, "first draw")
	<-r.updates
	// Queue the empty wake before the first draw arms its retry.
	o.update()
	close(r.resume)
	awaitSignal(t, r.updates, "wake without a frame")
	awaitSignal(t, r.retried, "retry after the empty wake")
}
