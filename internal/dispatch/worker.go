// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/Worker.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package dispatch

import (
	"runtime"
	"sync"

	"github.com/Gumplefik/mediakit-go/internal/trace"
)

// Worker ports Worker (Worker.swift:4-76): a single dedicated thread running
// enqueued jobs in FIFO order.
type Worker struct {
	// semaphore is a counting semaphore (DispatchSemaphore(value: 0),
	// Worker.swift:7), built from a mutex and a condition variable.
	semMu    sync.Mutex
	semCond  *sync.Cond
	semCount int

	// port: NSRecursiveLock becomes sync.Mutex; no locked block re-enters.
	lock     sync.Mutex
	queue    []func()
	canceled bool

	done chan struct{}
}

// NewWorker ports init() (Worker.swift:13-16): creates and starts the thread.
func NewWorker() *Worker {
	w := &Worker{done: make(chan struct{})}
	w.semCond = sync.NewCond(&w.semMu)
	go func() {
		// port: Thread(block:) is a dedicated OS thread.
		runtime.LockOSThread()
		trace.SetThreadRole("worker")
		defer trace.ClearThreadRole()
		defer close(w.done)
		w.loop()
	}()
	return w
}

// Cancel ports cancel() (Worker.swift:18-21). thread.cancel() only sets a flag
// on the Thread that loop never reads, so it has no Go counterpart.
func (w *Worker) Cancel() {
	w.signalCancel()
}

// Enqueue ports enqueue(_:) (Worker.swift:23-29).
func (w *Worker) Enqueue(job func()) {
	w.lock.Lock()
	w.queue = append(w.queue, job)
	w.lock.Unlock()

	w.signal()
}

// Wait blocks until the worker goroutine has returned.
//
// port: ARC keeps an object alive while a job holding it is queued or running;
// callers that tear an object down call Cancel then Wait so no job still uses
// it afterwards (no counterpart in Worker.swift).
//
// Wait must not be called from a job on the same worker: the worker
// goroutine would wait for itself and deadlock.
func (w *Worker) Wait() {
	<-w.done
}

// loop ports loop() (Worker.swift:31-42).
func (w *Worker) loop() {
	for {
		w.wait()

		if w.isCanceled() {
			return
		}

		job := w.getFirstJob()
		job()
	}
}

// signalCancel ports signalCancel() (Worker.swift:44-50).
func (w *Worker) signalCancel() {
	w.lock.Lock()
	w.canceled = true
	w.lock.Unlock()

	w.signal()
}

// isCanceled ports isCanceled() (Worker.swift:52-58).
func (w *Worker) isCanceled() bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	return w.canceled
}

// getFirstJob ports getFirstJob() (Worker.swift:60-66).
func (w *Worker) getFirstJob() func() {
	w.lock.Lock()
	defer w.lock.Unlock()
	job := w.queue[0]
	w.queue = w.queue[1:]
	return job
}

// signal is semaphore.signal().
func (w *Worker) signal() {
	w.semMu.Lock()
	w.semCount++
	w.semMu.Unlock()
	w.semCond.Signal()
}

// wait is semaphore.wait().
func (w *Worker) wait() {
	w.semMu.Lock()
	for w.semCount == 0 {
		w.semCond.Wait()
	}
	w.semCount--
	w.semMu.Unlock()
}
