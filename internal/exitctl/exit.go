// Package exitctl holds the replaceable exit(code) and Swift trap stand-ins.
package exitctl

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

// Exit is what upstream's exit(code) does: it calls the exit handler.
func Exit(code int) {
	exitMu.Lock()
	f := exitHandler
	exitMu.Unlock()
	if f == nil {
		f = os.Exit
	}
	f(code)
}

// Initialization records a result for any number of waiters.
type Initialization struct {
	done chan struct{}
	err  error
}

// NewInitialization returns an unfinished Initialization.
func NewInitialization() Initialization {
	return Initialization{done: make(chan struct{})}
}

// Finish records err and releases every waiter. Call it once.
func (i *Initialization) Finish(err error) {
	i.err = err
	close(i.done)
}

// Wait blocks until Finish and returns its error.
func (i *Initialization) Wait() error {
	<-i.done
	return i.err
}

// NotifyInitializationFailure keeps custom exit handlers off render and
// dispatcher goroutines. A Goexit still runs the deferred completion.
func NotifyInitializationFailure(err error, complete func(error)) {
	go func() {
		defer func() {
			if failure := recover(); failure != nil {
				err = fmt.Errorf("%w (exit handler panicked: %v)", err, failure)
			}
			complete(err)
		}()
		Exit(1)
	}()
}

// WaitForExitHandler runs the exit handler for err as NotifyInitializationFailure
// does and returns the error once the handler has finished.
func WaitForExitHandler(err error) error {
	result := make(chan error, 1)
	NotifyInitializationFailure(err, func(err error) { result <- err })
	return <-result
}

// Result returns whether Finish has run and, if so, its error, without
// blocking.
func (i *Initialization) Result() (done bool, err error) {
	select {
	case <-i.done:
		return true, i.err
	default:
		return false, nil
	}
}

// ForceUnwrapPanic is what a Swift force-unwrap of nil does.
const ForceUnwrapPanic = "Fatal error: Unexpectedly found nil while unwrapping an Optional value"
