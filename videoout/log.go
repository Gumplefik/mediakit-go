//go:build darwin || windows

package videoout

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type logEntry struct {
	ctx     context.Context
	handler slog.Handler
	record  slog.Record
}

// logBuffer is the bounded queue a host's handler drains on a goroutine of
// its own. Sending after stop is a no-op rather than a panic.
type logBuffer struct {
	mu     sync.RWMutex
	closed bool
	ch     chan logEntry
}

// queuedHandler keeps the host's Handle off both threads that own mpv.
// Derived handlers share the same queue. videoout only derives them when
// configuring a logger, never on the render or control thread.
type queuedHandler struct {
	slog.Handler
	q *logBuffer
}

func newLogQueue(logger *slog.Logger) (*slog.Logger, *queuedHandler) {
	if logger == nil {
		return slog.New(slog.DiscardHandler), nil
	}
	h := &queuedHandler{Handler: logger.Handler(), q: &logBuffer{ch: make(chan logEntry, 64)}}
	go func() {
		for entry := range h.q.ch {
			entry.handler.Handle(entry.ctx, entry.record)
		}
	}()
	return slog.New(h), h
}

// Enabled asks the host's handler, so records it would drop are never built
// or queued. slog requires Enabled to be fast; it runs on videoout's threads
// and must not call Close.
func (h *queuedHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.Handler.Enabled(ctx, level)
}

func (h *queuedHandler) Handle(ctx context.Context, rec slog.Record) error {
	h.q.mu.RLock()
	defer h.q.mu.RUnlock()
	if h.q.closed {
		return nil
	}
	select {
	case h.q.ch <- logEntry{ctx, h.Handler, rec.Clone()}:
	default:
	}
	return nil
}

func (h *queuedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &queuedHandler{Handler: h.Handler.WithAttrs(attrs), q: h.q}
}

func (h *queuedHandler) WithGroup(name string) slog.Handler {
	return &queuedHandler{Handler: h.Handler.WithGroup(name), q: h.q}
}

// stop runs once, after videoout's own producers have exited; a record
// logged after it is dropped. It does not wait for the host handler, which
// may itself be calling Close: the drain goroutine delivers the backlog and
// then ends.
func (h *queuedHandler) stop(closed bool) {
	if h == nil {
		return
	}
	if closed {
		r := slog.NewRecord(time.Now(), slog.LevelInfo, "videoout: closed", 0)
		if h.Enabled(context.Background(), r.Level) {
			h.Handle(context.Background(), r)
		}
	}
	h.q.mu.Lock()
	defer h.q.mu.Unlock()
	if !h.q.closed {
		h.q.closed = true
		close(h.q.ch)
	}
}
