// Ported from media_kit (https://github.com/media-kit/media-kit), media_kit_video/common/darwin/Classes/plugin/SwappableObjectManager.swift, commit 16ea556.
// Copyright (c) 2021 & onwards Hitesh Kumar Saini. MIT License; see LICENSE.media_kit.

package mediakit

import (
	"log"
	"slices"
	"sync"
)

// SwappableObjectManager ports SwappableObjectManager<T>
// (SwappableObjectManager.swift:16-108).
//
// port: NSRecursiveLock becomes a sync.Mutex. The only re-entrant path
// upstream is pushAsReady -> updateCurrent; updateCurrent is called with the
// lock already held and does not lock again.
type SwappableObjectManager[T any] struct {
	mu        sync.Mutex
	available []T
	ready     []T
	current   *T // _current: T?
}

// NewSwappableObjectManager ports init(objects:skipCheckArgs:)
// (SwappableObjectManager.swift:22-28).
func NewSwappableObjectManager[T any](objects []T, skipCheckArgs bool) *SwappableObjectManager[T] {
	if !skipCheckArgs {
		checkArgs(objects)
	}
	// port: Swift arrays are values; the manager keeps its own copy.
	return &SwappableObjectManager[T]{available: slices.Clone(objects)}
}

// Reinit ports reinit(objects:skipCheckArgs:) (SwappableObjectManager.swift:30-43).
func (m *SwappableObjectManager[T]) Reinit(objects []T, skipCheckArgs bool) {
	if !skipCheckArgs {
		checkArgs(objects)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// port: Swift arrays are values; the manager keeps its own copy.
	m.available = slices.Clone(objects)
	m.ready = nil
	m.current = nil
}

// NextAvailable ports nextAvailable() (SwappableObjectManager.swift:45-57).
func (m *SwappableObjectManager[T]) NextAvailable() (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.available) > 0 {
		o := m.available[0]
		m.available = m.available[1:]
		return o, true
	}
	var zero T
	return zero, false
}

// PushAsReady ports pushAsReady(_:) (SwappableObjectManager.swift:59-67).
func (m *SwappableObjectManager[T]) PushAsReady(object T) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ready = append(m.ready, object)
	m.updateCurrent()
}

// Current ports the current getter (SwappableObjectManager.swift:69-76).
func (m *SwappableObjectManager[T]) Current() (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current == nil {
		var zero T
		return zero, false
	}
	return *m.current, true
}

// currentRetaining is Current, calling hold(current) before the lock is
// released.
//
// port: Swift's getter returns a strong reference, retained while the lock is
// held; hold retains in the Go stand-in for ARC (arc), so a concurrent
// reinit cannot deinit the object in between.
func (m *SwappableObjectManager[T]) currentRetaining(hold func(T)) (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current == nil {
		var zero T
		return zero, false
	}
	hold(*m.current)
	return *m.current, true
}

// updateCurrent ports updateCurrent() (SwappableObjectManager.swift:78-101).
// port: the caller holds m.mu (see the type comment).
func (m *SwappableObjectManager[T]) updateCurrent() {
	if len(m.ready) == 0 {
		return
	}
	next := m.ready[0]
	m.ready = m.ready[1:]

	old := m.current
	m.current = &next

	if old == nil {
		return
	}

	m.available = append(m.available, *old)
}

// checkArgs ports checkArgs(_:) (SwappableObjectManager.swift:103-107).
func checkArgs[T any](objects []T) {
	if len(objects) < 2 {
		log.Printf("SwappableObjectManager: require at least two objects to work")
	}
}

// owned returns every object the manager holds: available, then ready, then
// current.
//
// port: Swift's reinit drops these references and ARC releases them; Go
// owners call owned before Reinit to release them explicitly, in the order
// the arrays and _current are reassigned (no counterpart in
// SwappableObjectManager.swift).
func (m *SwappableObjectManager[T]) owned() []T {
	m.mu.Lock()
	defer m.mu.Unlock()

	objects := make([]T, 0, len(m.available)+len(m.ready)+1)
	objects = append(objects, m.available...)
	objects = append(objects, m.ready...)
	if m.current != nil {
		objects = append(objects, *m.current)
	}
	return objects
}
