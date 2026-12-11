package video

import (
	"fmt"
	"os"
	"sync"
)

var (
	exitMu      sync.Mutex
	exitHandler func(code int)
)

// SetExitHandler replaces what upstream's exit(code) does. A nil handler
// restores os.Exit.
//
// port: on initialization failure the handler runs on a separate goroutine. It may
// return or call runtime.Goexit to keep the process running. The initialization
// error is delivered after the handler finishes. A handler panic is reported
// with that error.
func SetExitHandler(f func(code int)) {
	exitMu.Lock()
	exitHandler = f
	exitMu.Unlock()
}

func exit(code int) {
	exitMu.Lock()
	f := exitHandler
	exitMu.Unlock()
	if f == nil {
		f = os.Exit
	}
	f(code)
}

// initialization records a result for any number of waiters.
type initialization struct {
	done chan struct{}
	err  error
}

func newInitialization() initialization {
	return initialization{done: make(chan struct{})}
}

func (i *initialization) finish(err error) {
	i.err = err
	close(i.done)
}

func (i *initialization) wait() error {
	<-i.done
	return i.err
}

// notifyInitializationFailure keeps custom exit handlers off render and
// dispatcher goroutines. A Goexit still runs the deferred completion.
func notifyInitializationFailure(err error, complete func(error)) {
	go func() {
		defer func() {
			if failure := recover(); failure != nil {
				err = fmt.Errorf("%w (exit handler panicked: %v)", err, failure)
			}
			complete(err)
		}()
		exit(1)
	}()
}

func waitForExitHandler(err error) error {
	result := make(chan error, 1)
	notifyInitializationFailure(err, func(err error) { result <- err })
	return <-result
}
