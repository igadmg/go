// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"sync"
	"testing"
	"time"
)

type worldTestSystem struct {
	System
	updates int
}

func (s *worldTestSystem) Dispose()               {}
func (s *worldTestSystem) Update(_ time.Duration) { s.updates++ }

// Scheduling (or unscheduling) a task during a running frame — including from
// within a task that is itself currently executing — must not take effect
// until the next Update call, so a concurrently running Run() never observes
// a mutating task queue.
func TestWorldScheduleIsDeferredToNextUpdate(t *testing.T) {
	w := MakeWorld()

	var mu sync.Mutex
	ran := 0

	trigger := MakeTask(0, func() {
		w.Schedule(MakeTask(0, func() {
			mu.Lock()
			ran++
			mu.Unlock()
		}))
	})
	w.Schedule(trigger)

	w.Update(16 * time.Millisecond) // frame 1: trigger runs and schedules the extra task
	mu.Lock()
	got := ran
	mu.Unlock()
	if got != 0 {
		t.Fatalf("extra task ran in the same frame it was scheduled, ran=%d", got)
	}

	w.Update(16 * time.Millisecond) // frame 2: the extra task scheduled last frame should now run
	mu.Lock()
	got = ran
	mu.Unlock()
	if got != 1 {
		t.Fatalf("expected extra task to run on the next Update, ran=%d", got)
	}
}

func TestWorldRemoveSystemUnschedulesItsTask(t *testing.T) {
	w := MakeWorld()
	s := &worldTestSystem{}
	w.AddSystem(s)

	w.Update(16 * time.Millisecond)
	if s.updates != 1 {
		t.Fatalf("expected system to run once, got %d", s.updates)
	}

	w.RemoveSystem(s)

	w.Update(16 * time.Millisecond) // removal is pending, applied at the start of this Update
	if s.updates != 1 {
		t.Fatalf("expected system to stop running after RemoveSystem, got %d", s.updates)
	}
}

// Dispose takes the tasks of its systems out of the queue: a later Update ran
// systems that were released already (R87).
func TestWorldDisposeUnschedulesSystems(t *testing.T) {
	w := MakeWorld()
	s := &worldTestSystem{}
	w.AddSystem(s)
	w.Update(time.Millisecond)
	w.Dispose()
	w.Update(time.Millisecond)
	if s.updates != 1 {
		t.Fatalf("the system ran %d times, want 1: it was released before the second Update", s.updates)
	}
	if len(w.Systems) != 0 || len(w.systemTasks) != 0 {
		t.Fatalf("Dispose left %d systems and %d tasks", len(w.Systems), len(w.systemTasks))
	}
}

// A system added twice got two tasks, and RemoveSystem knew only the second
// one: the first ran forever (R87). It is a mistake of the program.
func TestWorldAddSystemTwicePanics(t *testing.T) {
	w := MakeWorld()
	s := &worldTestSystem{}
	w.AddSystem(s)
	wantPanic(t, "AddSystem", func() { w.AddSystem(s) })

	// The first registration is whole, and a removed system may come back.
	w.RemoveSystem(s)
	w.Update(time.Millisecond)
	if s.updates != 0 {
		t.Fatalf("the removed system ran %d times", s.updates)
	}
	w.AddSystem(s)
	w.Update(time.Millisecond)
	if s.updates != 1 {
		t.Fatalf("the system added again ran %d times, want 1", s.updates)
	}
}
