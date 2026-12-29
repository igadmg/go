// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type waitFn = func(time.Duration) bool

// A process goes on in the frame that its wait ends in, after the tasks.
func TestProcess(t *testing.T) {
	w := MakeWorld()
	var log []string
	add := func(s string) { log = append(log, s) }
	frame := 0
	w.Schedule(MakeTask(0, func() { frame++; add(fmt.Sprint("frame", frame)) }))
	p := w.Go(func(wait waitFn) {
		add("a1")
		wait(20 * time.Millisecond)
		add("a2")
		w.Go(func(wait waitFn) { add("c") }) // in the next frame
		wait(0)
		add("a3")
	})
	w.Go(func(wait waitFn) { add("b") })
	if len(log) != 0 || Processes() != 2 {
		t.Fatalf("before the frame: %v, %d processes", log, Processes())
	}
	for range 5 {
		w.Update(10 * time.Millisecond)
	}
	want := "frame1 a1 b frame2 frame3 a2 frame4 a3 c frame5"
	if got := strings.Join(log, " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if !p.Done() || Processes() != 0 {
		t.Errorf("done %v, %d processes left", p.Done(), Processes())
	}
}

func TestProcessStop(t *testing.T) {
	w := MakeWorld()
	var log []string
	body := func(name string) func(waitFn) {
		return func(wait waitFn) {
			log = append(log, name)
			for wait(0) {
			}
			log = append(log, name+" ends")
		}
	}
	a := w.Go(body("a"))
	w.Go(body("b"))
	w.Go(body("c"))
	w.Update(0)
	a.Stop()
	w.Update(0)
	if !a.Done() || !slices.Equal(log, []string{"a", "b", "c", "a ends"}) {
		t.Errorf("after Stop: %v", log)
	}
	never := w.Go(body("never"))
	never.Stop()
	w.Update(0)
	w.Go(body("late"))
	log = nil
	w.Dispose()
	if !slices.Equal(log, []string{"c ends", "b ends"}) || !never.Done() || Processes() != 0 {
		t.Errorf("after Dispose: %v, %d processes", log, Processes())
	}

	// A process may stop itself and the world.
	log = nil
	w.Go(func(wait waitFn) {
		w.Dispose()
		log = append(log, fmt.Sprint(wait(time.Hour)))
	})
	w.Update(0)
	w.Update(0)
	if !slices.Equal(log, []string{"false"}) || Processes() != 0 {
		t.Errorf("Dispose in a process: %v, %d processes", log, Processes())
	}
}

// A process that calls World.Dispose ends the others at once and itself in the
// same step: nobody may call Update again.
func TestProcessDisposesWorld(t *testing.T) {
	for self := range 3 { // the place of the one that calls Dispose
		w := MakeWorld()
		var log []string
		for i := range 3 {
			w.Go(func(wait waitFn) {
				wait(0)
				if i == self {
					w.Go(func(waitFn) { t.Error("a process started before Dispose ran") })
					w.Dispose()
				}
				log = append(log, fmt.Sprint(i, wait(time.Hour)))
			})
		}
		w.Update(0)
		w.Update(0)
		if len(log) != 3 || log[2] != fmt.Sprint(self, false) || Processes() != 0 {
			t.Errorf("Dispose in process %d: %v, %d processes", self, log, Processes())
		}
		w.Update(0)
	}
}

func TestProcessPanic(t *testing.T) {
	w := MakeWorld()
	err := errors.New("boom")
	w.Go(func(wait waitFn) { wait(0); panic(err) })
	w.Update(0)
	func() {
		defer func() {
			p, ok := recover().(*TaskPanic)
			if !ok || !errors.Is(p, err) || !strings.Contains(p.Task, "TestProcessPanic") || !strings.Contains(string(p.Stack), "process_test.go") {
				t.Errorf("panicked with %v", p)
			}
		}()
		w.Update(0)
	}()
	if Processes() != 0 {
		t.Errorf("%d processes left", Processes())
	}
	w.Update(0)
}

// The game loop is locked to an OS thread, and a task on another goroutine
// starts the process.
func TestProcessLockedThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := MakeWorld()
	steps := 0
	started := false
	w.Schedule(MakeTask(0, func() {
		if !started {
			started = true
			w.Go(func(wait waitFn) {
				for range 3 {
					steps++
					wait(0)
				}
			})
		}
	}))
	for range 5 {
		w.Update(0)
	}
	if steps != 3 || Processes() != 0 {
		t.Errorf("%d steps, %d processes left", steps, Processes())
	}
}

// Nothing renumbers the entities that a process may hold.
func TestProcessHoldsSave(t *testing.T) {
	w := MakeWorld()
	w.Go(func(wait waitFn) { wait(0) })
	w.Update(0)
	func() {
		defer BetweenFrames()()
		if err := Save(nil); !errors.Is(err, ErrProcessRuns) {
			t.Errorf("Save: %v", err)
		}
		if err := Load(nil); !errors.Is(err, ErrProcessRuns) {
			t.Errorf("Load: %v", err)
		}
		defer func() {
			if recover() == nil {
				t.Error("PackWorlds ran")
			}
		}()
		PackWorlds()
	}()
	w.Update(0)
	defer BetweenFrames()()
	PackWorlds()
}
