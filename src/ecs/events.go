// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"sync"
)

// Events is the queue of one event type in a world. An event type is a
// struct whose ecs.MetaTag says ecs:"event"; a world lists it as it lists an
// entity, and gets a field of this type for it:
//
//	type GfxPreUpdateEvent struct {
//		ecs.MetaTag `ecs:"event"`
//		Action func()
//	}
//
//	type MainWorld world {
//		GfxPreUpdateEvent // field GfxPreUpdateEvent ecs.Events[GfxPreUpdateEvent]
//	}
//
//	w.GfxPreUpdateEvent.Schedule(GfxPreUpdateEvent{Action: f})
//	for e := range w.GfxPreUpdateEvent.Do() { e.Action() }
//
// Schedule may be called from any goroutine. Do takes the events scheduled
// so far: an event scheduled while they are handled waits for the next Do.
// Events are not saved.
type Events[T any] struct {
	mu     sync.Mutex
	queue  []T
	handle []T // the queue Do hands out, reused
}

// Schedule queues e for the next Do.
func (q *Events[T]) Schedule(e T) {
	q.mu.Lock()
	q.queue = append(q.queue, e)
	q.mu.Unlock()
}

// Do yields the events scheduled so far, in order, and removes them. If the
// loop stops early, the events it did not take stay queued, ahead of those
// scheduled meanwhile.
func (q *Events[T]) Do() iter.Seq[T] {
	return func(yield func(T) bool) {
		q.mu.Lock()
		taken := q.queue
		q.queue = q.handle[:0]
		q.handle = nil
		q.mu.Unlock()

		for i, e := range taken {
			if !yield(e) {
				q.mu.Lock()
				q.queue = append(append([]T(nil), taken[i+1:]...), q.queue...)
				q.mu.Unlock()
				return
			}
		}

		clear(taken)
		q.mu.Lock()
		if q.handle == nil {
			q.handle = taken[:0]
		}
		q.mu.Unlock()
	}
}

// EcsRemapIds rewrites the ids in the queued events (PackWorlds, D60).
func (q *Events[T]) EcsRemapIds(fn func(Id) Id) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.queue {
		RemapValue(&q.queue[i], fn)
	}
}

// Len is the number of queued events.
func (q *Events[T]) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.queue)
}

// Reset drops the queued events. World.Destroy resets every queue.
func (q *Events[T]) Reset() {
	q.mu.Lock()
	clear(q.queue)
	q.queue = q.queue[:0]
	q.mu.Unlock()
}
