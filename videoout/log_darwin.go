package videoout

import (
	"context"
	"log/slog"
	"time"
)

type logEntry struct {
	ctx     context.Context
	handler slog.Handler
	record  slog.Record
}

// queuedHandler keeps host logging code off both threads that own mpv.
// Derived handlers share the same bounded queue. videoout only derives them
// when configuring a logger, never on the render or control thread.
type queuedHandler struct {
	slog.Handler
	queue chan logEntry
}

func newLogQueue(logger *slog.Logger) (*slog.Logger, *queuedHandler) {
	if logger == nil {
		return slog.New(slog.DiscardHandler), nil
	}
	h := &queuedHandler{Handler: logger.Handler(), queue: make(chan logEntry, 64)}
	go func() {
		for entry := range h.queue {
			if entry.handler.Enabled(entry.ctx, entry.record.Level) {
				entry.handler.Handle(entry.ctx, entry.record)
			}
		}
	}()
	return slog.New(h), h
}

func (h *queuedHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *queuedHandler) Handle(ctx context.Context, rec slog.Record) error {
	select {
	case h.queue <- logEntry{ctx, h.Handler, rec.Clone()}:
	default:
	}
	return nil
}

func (h *queuedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &queuedHandler{Handler: h.Handler.WithAttrs(attrs), queue: h.queue}
}

func (h *queuedHandler) WithGroup(name string) slog.Handler {
	return &queuedHandler{Handler: h.Handler.WithGroup(name), queue: h.queue}
}

// stop runs once after all producers have exited. Drop the backlog without
// waiting for an in-flight host handler. It may itself be calling Close.
func (h *queuedHandler) stop(closed bool) {
	if h == nil {
		return
	}
	for {
		select {
		case <-h.queue:
			continue
		default:
		}
		break
	}
	if closed {
		h.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "videoout: closed", 0))
	}
	close(h.queue)
}
