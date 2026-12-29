// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"iter"
	"runtime/debug"
	"slices"
	"sync/atomic"
	"time"
)

// Process is work that takes many frames: the turn of a computer player, a
// question to the player. It is written as one function that waits in the
// middle, and World.Go runs it (D120).
type Process struct {
	name string
	seq  iter.Seq[time.Duration]
	next func() (time.Duration, bool) // of iter.Pull; nil before the first step
	stop func()

	left     time.Duration // to wait before the next step
	stepping bool
	stopped  atomic.Bool // by Stop
	done     atomic.Bool
}

// Go starts a process. seq is a function that calls its argument to wait:
//
//	w.Go(func(wait func(time.Duration) bool) {
//		for u := range units {
//			move(u)
//			if !wait(100 * time.Millisecond) {
//				return
//			}
//		}
//	})
//
// wait gives way to the frame and returns in the first one that ends the given
// time later, by the dt of World.Update; wait(0) returns in the next frame. It
// returns false when the process is to end: Process.Stop or World.Dispose.
//
// The processes run at the end of World.Update, after all tasks, one by one in
// the order they were started, on the goroutine that called Update. So a
// process may do what a task that runs alone may, with no locks. One started
// by a task takes its first step in the same frame, one started by a process
// in the next.
//
// Save, Load and PackWorlds renumber the entities, and nothing would fix an
// entity or an Id in a variable of a process. So they refuse to run until
// every process has ended (Processes). Keep in a component what has to outlive
// a save.
//
// Go may be called from any goroutine.
func (w *World) Go(seq iter.Seq[time.Duration]) *Process {
	p := &Process{name: funcName(seq), seq: seq}
	liveProcesses.Add(1)
	w.started.Do(func(v []*Process) []*Process { return append(v, p) })
	return p
}

// Stop asks the process to end: the wait it is in returns false at the end of
// the frame. A process that has not taken a step is dropped. Stop may be called
// from anywhere; in the process itself every later wait returns false at once.
func (p *Process) Stop() { p.stopped.Store(true) }

// Done reports whether the process has ended.
func (p *Process) Done() bool { return p.done.Load() }

var liveProcesses atomic.Int32

// Processes returns the number of processes that have not ended, of all
// worlds. While there are any, Save, Load and PackWorlds do not run.
func Processes() int { return int(liveProcesses.Load()) }

// ErrProcessRuns is returned by Save and Load called while a process runs.
var ErrProcessRuns = errors.New("ecs: Save and Load renumber the entities that a running process may hold; call them when ecs.Processes is 0")

// checkFrame returns why PackWorlds, Save and Load cannot run now, or nil.
func checkFrame() error {
	if !IsBetweenFrames() {
		return ErrNotBetweenFrames
	}
	if Processes() > 0 {
		return ErrProcessRuns
	}
	return nil
}

// stepProcesses runs every process up to its next wait.
func (w *World) stepProcesses(dt time.Duration) {
	w.takeStarted()
	if len(w.processes) == 0 {
		return
	}
	defer func() {
		w.processes = slices.DeleteFunc(w.processes, (*Process).Done)
	}()
	for _, p := range w.processes {
		p.step(dt)
	}
}

func (w *World) takeStarted() {
	w.started.Do(func(v []*Process) []*Process {
		w.processes = append(w.processes, v...)
		return nil
	})
}

// stopProcesses ends every process, the last one started first.
func (w *World) stopProcesses() {
	w.takeStarted()
	for _, p := range slices.Backward(w.processes) {
		p.Stop()
		if !p.stepping { // it called Dispose; it ends in its next wait
			p.step(0)
		}
	}
	// A copy: stepProcesses may be in the middle of the slice.
	w.processes = slices.DeleteFunc(slices.Clone(w.processes), (*Process).Done)
}

func (p *Process) step(dt time.Duration) {
	if p.done.Load() {
		return
	}
	stopped := p.stopped.Load()
	if p.next != nil && !stopped {
		if p.left -= dt; p.left > 0 {
			return
		}
	}
	p.stepping = true
	more := false
	defer func() { // also after a panic of the process
		p.stepping = false
		if !more {
			p.done.Store(true)
			liveProcesses.Add(-1)
		}
	}()
	if stopped {
		if p.stop != nil {
			p.stop()
		}
		return
	}
	if p.next == nil {
		// Not in Go: a coroutine belongs to the OS thread that its maker is
		// locked to, if any.
		p.next, p.stop = iter.Pull(p.run)
	}
	p.left, more = p.next()
}

// run is seq that says in its panic whose it is.
func (p *Process) run(wait func(time.Duration) bool) {
	defer func() {
		if v := recover(); v != nil {
			panic(&TaskPanic{Task: p.name, Value: v, Stack: debug.Stack()})
		}
	}()
	p.seq(func(d time.Duration) bool {
		// One that stopped itself or its world ends now: there may be no later
		// Update to end it.
		return !p.stopped.Load() && wait(d)
	})
}
