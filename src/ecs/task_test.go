// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"slices"
	"sync"
	"testing"
)

func printFunc(text string) func() {
	return func() {
		fmt.Println(text)
	}
}

func runTasks(q TaskQueue) {
	wg := sync.WaitGroup{}
	for batch := range q.BatchTasks() {
		for _, task := range batch {
			wg.Go(task.fn)
		}
		wg.Wait()
	}
}

func TestTaskQueueSimple(t *testing.T) {
	q := TaskQueue{}

	q = q.Schedule(MakeTask(0, printFunc("Phase 0: 0")))
	q = q.Schedule(MakeTask(0, printFunc("Phase 0: 1")))
	q = q.Schedule(MakeTask(1, printFunc("Phase 1")))

	runTasks(q)
}

func TestTaskQueue(t *testing.T) {
	q := TaskQueue{}

	{
		t := MakeTask(0, printFunc("Phase 0: 0"))
		t.Block(1)
		q = q.Schedule(t)
	}
	{
		t := MakeTask(0, printFunc("Phase 0: 1"))
		t.Read(1)
		t.Block(2)
		q = q.Schedule(t)
	}
	{
		t := MakeTask(1, printFunc("Phase 1"))
		t.Read(1)
		t.Read(2)
		t.Block(3)
		q = q.Schedule(t)
	}

	runTasks(q)
}

// Regression test: scheduling a task that must be inserted in the middle of
// the queue used to overwrite (and thereby lose) the task already occupying
// that slot, while leaving a stale duplicate of the moved task behind.
func TestTaskQueueScheduleDoesNotLoseTasks(t *testing.T) {
	q := TaskQueue{}

	mk := func(blocks, reads []TypeT) Task {
		tk := MakeTask(0, func() {})
		for _, b := range blocks {
			tk.Block(b)
		}
		for _, r := range reads {
			tk.Read(r)
		}
		return tk
	}

	a := mk([]TypeT{1}, nil)
	b := mk([]TypeT{2}, nil)
	c := mk([]TypeT{3}, nil)
	d := mk(nil, []TypeT{1}) // depends on a, must end up scheduled after it

	q = q.Schedule(a)
	q = q.Schedule(b)
	q = q.Schedule(c)
	q = q.Schedule(d)

	if len(q) != 4 {
		t.Fatalf("expected 4 tasks in queue, got %d", len(q))
	}

	ids := map[TaskId]bool{a.Id(): true, b.Id(): true, c.Id(): true, d.Id(): true}
	for _, tk := range q {
		if !ids[tk.Id()] {
			t.Fatalf("queue contains unexpected task id %v", tk.Id())
		}
		delete(ids, tk.Id())
	}
	if len(ids) != 0 {
		t.Fatalf("queue is missing tasks: %v", ids)
	}

	ai := slices.IndexFunc(q, func(tk Task) bool { return tk.Id() == a.Id() })
	di := slices.IndexFunc(q, func(tk Task) bool { return tk.Id() == d.Id() })
	if di <= ai {
		t.Fatalf("expected d (reads what a writes) to be scheduled after a: a at %d, d at %d", ai, di)
	}
}

// Regression test: a reader scheduled before a later writer of the same type
// must still be ordered/batched so the writer never runs concurrently with it.
func TestTaskQueueScheduleOrdersReaderBeforeLaterWriter(t *testing.T) {
	q := TaskQueue{}

	var mu sync.Mutex
	var trace []string

	record := func(name string) func() {
		return func() {
			mu.Lock()
			trace = append(trace, name)
			mu.Unlock()
		}
	}

	reader := MakeTask(0, record("reader"))
	reader.Read(1)
	q = q.Schedule(reader)

	writer := MakeTask(0, record("writer"))
	writer.Block(1)
	q = q.Schedule(writer)

	independent := MakeTask(0, record("independent"))
	independent.Block(2)
	q = q.Schedule(independent)

	runTasks(q)

	ri := slices.Index(trace, "reader")
	wi := slices.Index(trace, "writer")
	if ri < 0 || wi < 0 {
		t.Fatalf("expected both reader and writer to run, trace=%v", trace)
	}
	if wi < ri {
		t.Fatalf("writer ran before reader: trace=%v", trace)
	}
}

func TestPackageOf(t *testing.T) {
	a, b := &TypeId{Name: "example.test/pkgof.A"}, &TypeId{Name: "example.test/pkgof2.B"}
	pa := RegisterPackage("example.test/pkgof", []*TypeId{a}, nil)
	pb := RegisterPackage("example.test/pkgof2", []*TypeId{b}, nil)
	if got := PackageOf(a.Id); got != pa.Id {
		t.Errorf("PackageOf(A) = %d, want %d", got, pa.Id)
	}
	if got := PackageOf(b.Id); got != pb.Id || got == pa.Id {
		t.Errorf("PackageOf(B) = %d, want %d", got, pb.Id)
	}
	if got := PackageOf(InvalidType); got != 0 {
		t.Errorf("PackageOf(InvalidType) = %d, want 0", got)
	}
}

// WallBlock gives a task exclusive access to a whole package: it must
// conflict with any other task that touches any type in that package, even
// one it never enumerated individually.
func TestTaskWallBlockConflictsWithPackageMembers(t *testing.T) {
	q := TaskQueue{}

	a := &TypeId{Name: "example.test/wallblock.A"}
	pkgA := RegisterPackage("example.test/wallblock", []*TypeId{a}, nil).Id
	typeInA := a.Id

	var mu sync.Mutex
	var trace []string
	record := func(name string) func() {
		return func() {
			mu.Lock()
			trace = append(trace, name)
			mu.Unlock()
		}
	}

	walled := MakeTask(0, record("walled")).WallBlock(pkgA)
	q = q.Schedule(walled)

	reader := MakeTask(0, record("reader")).Read(typeInA)
	q = q.Schedule(reader)

	runTasks(q)

	wi := slices.Index(trace, "walled")
	ri := slices.Index(trace, "reader")
	if wi < 0 || ri < 0 {
		t.Fatalf("expected both tasks to run, trace=%v", trace)
	}
	if ri < wi {
		t.Fatalf("reader (of a type inside the walled package) ran before the wall: trace=%v", trace)
	}
}

// WallRead only conflicts with writers into the package; other readers, and
// tasks touching unrelated packages, may still batch concurrently with it.
func TestTaskWallReadAllowsConcurrentReadsButBlocksWriters(t *testing.T) {
	a := &TypeId{Name: "example.test/wallread.A"}
	pkgA := RegisterPackage("example.test/wallread", []*TypeId{a}, nil).Id
	typeInA := a.Id

	{
		q := TaskQueue{}
		wallReader := MakeTask(0, func() {}).WallRead(pkgA)
		otherReader := MakeTask(0, func() {}).Read(typeInA)
		q = q.Schedule(wallReader)
		q = q.Schedule(otherReader)

		batches := slices.Collect(q.BatchTasks())
		if len(batches) != 1 {
			t.Fatalf("expected wall-reader and reader to batch together, got %d batches", len(batches))
		}
	}

	{
		q := TaskQueue{}
		wallReader := MakeTask(0, func() {}).WallRead(pkgA)
		writer := MakeTask(0, func() {}).Block(typeInA)
		q = q.Schedule(wallReader)
		q = q.Schedule(writer)

		batches := slices.Collect(q.BatchTasks())
		if len(batches) != 2 {
			t.Fatalf("expected wall-reader and writer to be in separate batches, got %d batches", len(batches))
		}
	}
}

func TestTaskQueueUnschedule(t *testing.T) {
	q := TaskQueue{}

	a := MakeTask(0, func() {})
	b := MakeTask(0, func() {})
	q = q.Schedule(a)
	q = q.Schedule(b)

	q = q.Unschedule(a.Id())

	if len(q) != 1 {
		t.Fatalf("expected 1 task after unschedule, got %d", len(q))
	}
	if q[0].Id() != b.Id() {
		t.Fatalf("expected remaining task to be b, got id %v", q[0].Id())
	}
}
