// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func goid() string {
	b := make([]byte, 64)
	return strings.Fields(string(b[:runtime.Stack(b, false)]))[1]
}

// Whatever the graph runs at the same time, a frame gives what the tasks give
// one by one, in the order they were scheduled in. With -race this also says
// that tasks of a conflict never run together.
func TestWorldUpdateIsSerial(t *testing.T) {
	seeds := uint64(300)
	if testing.Short() {
		seeds = 50
	}
	for seed := range seeds {
		frame := func(cells []int) []Task {
			r := rand.New(rand.NewPCG(seed, 1))
			var tasks []Task
			for n := range 25 {
				var reads, writes []int
				task := MakeTask(r.IntN(3), func() { // the phase means nothing
					sum := n
					for _, c := range reads {
						sum = sum*31 + cells[c]
					}
					for _, c := range writes {
						cells[c] = cells[c]*17 + sum
					}
				})
				for c := range cells {
					id := TypeT(ComponentTypeBase + 1000 + TypeT(c))
					switch r.IntN(8) {
					case 0:
						writes = append(writes, c)
						task = task.Block(id)
					case 1:
						reads = append(reads, c)
						task = task.Read(id)
					}
				}
				if r.IntN(5) == 0 {
					task = task.OnMainThread()
				}
				if r.IntN(12) == 0 {
					task = task.Alone()
				}
				tasks = append(tasks, task)
			}
			return tasks
		}
		want, got := make([]int, 8), make([]int, 8)
		for i := range want {
			want[i], got[i] = i, i
		}
		w := MakeWorld()
		for _, task := range frame(got) {
			w.Schedule(task)
		}
		serial := frame(want)
		for range 3 {
			for _, task := range serial {
				task.fn()
			}
			w.Update(1)
		}
		if !slices.Equal(want, got) {
			t.Fatalf("seed %d: one by one %v, the graph %v\n%s", seed, want, got, w.Explain())
		}
	}
}

// A task starts when those it waits for have ended. In batches slow and first
// ran together, and then waited for one another for good: second is in the
// next batch.
func TestWorldUpdateDoesNotWaitForUnrelated(t *testing.T) {
	const a, b = ComponentTypeBase + 1, ComponentTypeBase + 2
	w := MakeWorld()
	ran := make(chan void)
	w.Schedule(MakeTask(0, func() {
		select {
		case <-ran:
		case <-time.After(10 * time.Second):
			t.Error("the task that waits only for the first one did not start")
		}
	}).Block(b))
	w.Schedule(MakeTask(0, func() {}).Block(a))
	w.Schedule(MakeTask(0, func() { close(ran) }).Read(a))
	w.Update(1)
}

// A task that does not say what it uses runs with no other one next to it.
func TestTaskWithoutBarriersRunsAlone(t *testing.T) {
	const a = ComponentTypeBase + 1
	batches := func(tasks ...Task) int {
		return len(slices.Collect(TaskQueue(tasks).BatchTasks()))
	}
	silent := func() Task { return MakeTask(0, func() {}) }
	if n := batches(silent(), silent().Read(a)); n != 2 {
		t.Errorf("a task without barriers and a reader: %d batches, want 2", n)
	}
	if n := batches(silent(), silent()); n != 2 {
		t.Errorf("two tasks without barriers: %d batches, want 2", n)
	}
	if n := batches(silent().Read(a), silent().Read(a)); n != 1 {
		t.Errorf("two readers: %d batches, want 1", n)
	}
	if n := batches(silent().Read(a).Alone(), silent().Read(a)); n != 2 {
		t.Errorf("a reader and one with Alone: %d batches, want 2", n)
	}
}

type descQuery struct {
	usesQuery
	desc TypeDesc
}

func (q descQuery) EcsDesc() *TypeDesc { return &q.desc }

// An entity in a barrier stands for its components: Make and Free of it
// change the storage that the queries of them walk.
func TestTaskEntityCoversItsComponents(t *testing.T) {
	const pkg = "example.test/entitybarrier"
	ent := &TypeId{Name: pkg + ".Mover"}
	RegisterPackage(pkg, []*TypeId{ent}, []*TypeDesc{{
		Name: ent.Name, Kind: KindArchetype,
		Components: []Access{
			{Component: pkg + ".Goal", Write: true},
			{Component: pkg + ".Place", Write: true, Part: true},
		},
	}})
	uses := func(name string, write bool) Task {
		return MakeTask(0, nil).Uses(usesQuery{{Component: pkg + "." + name, Write: write}})
	}
	for _, c := range []struct {
		what string
		a, b Task
		want string
	}{
		{"writer of the entity, reader of a component", MakeTask(0, nil).BlockType(ent), uses("Goal", false), "entitybarrier.Goal"},
		{"writer of the entity, reader of a part", MakeTask(0, nil).BlockType(ent), uses("Place", false), "entitybarrier.Place"},
		{"writer of the entity, another component", MakeTask(0, nil).BlockType(ent), uses("Other", true), ""},
		{"reader of the entity, writer of a component", MakeTask(0, nil).ReadType(ent), uses("Goal", true), "entitybarrier.Goal"},
		{"reader of the entity, reader of a component", MakeTask(0, nil).ReadType(ent), uses("Goal", false), ""},
	} {
		if got := c.a.barriers.conflict(c.b.barriers); got != c.want {
			t.Errorf("%s: conflict %q, want %q", c.what, got, c.want)
		}
		if got := c.b.barriers.conflict(c.a.barriers); got != c.want {
			t.Errorf("%s, the other way round: conflict %q, want %q", c.what, got, c.want)
		}
	}
}

// A query whose fields are all optional finds entities without any of them.
func TestTaskOfOptionalQueryRunsAlone(t *testing.T) {
	q := descQuery{usesQuery: usesQuery{{Component: "example.test/optional.Pos"}}}
	q.desc.Fields = []FieldDesc{{Name: "Pos", Flags: FlagOptional | FlagRead}, {Name: "_", Flags: FlagAbsent}}
	if !MakeTask(0, nil).Uses(q).barriers.alone() {
		t.Error("the task of a query with only optional fields does not run alone")
	}
	q.desc.Fields = append(q.desc.Fields, FieldDesc{Name: "Vel"})
	if MakeTask(0, nil).Uses(q).barriers.alone() {
		t.Error("the task of a query with a required field runs alone")
	}
}

type osTestSystem struct {
	worldTestSystem
	ran string
}

func (*osTestSystem) IsOsThread() bool         { return true }
func (s *osTestSystem) Update(_ time.Duration) { s.ran = goid() }

func TestMainThreadTasksRunOnTheCaller(t *testing.T) {
	const a = ComponentTypeBase + 1
	w := MakeWorld()
	s := &osTestSystem{}
	w.AddSystem(s)
	var order []int
	for i := range 5 {
		w.Schedule(MakeTask(0, func() {
			order = append(order, i)
			if goid() != s.ran {
				t.Error("a task of the main thread ran on another goroutine")
			}
		}).Read(a).OnMainThread())
	}
	w.Update(1)
	if s.ran != goid() {
		t.Error("an OsSystemI ran on another goroutine")
	}
	if !slices.Equal(order, []int{0, 1, 2, 3, 4}) {
		t.Errorf("the ready tasks of the main thread ran in the order %v", order)
	}
}

func TestTaskPanic(t *testing.T) {
	const a, b = ComponentTypeBase + 1, ComponentTypeBase + 2
	errBoom := errors.New("boom")
	for _, onMain := range []bool{false, true} {
		t.Run(fmt.Sprintf("main=%v", onMain), func(t *testing.T) {
			w := MakeWorld()
			boom := true
			var after, ended atomic.Int32
			started := make(chan void, 1)
			w.Schedule(MakeTask(0, func() {
				started <- none
				time.Sleep(20 * time.Millisecond)
				ended.Add(1)
			}).Block(b))
			bad := MakeTask(0, func() {
				<-started
				if boom {
					panic(errBoom)
				}
			}).Block(a).Named("bad")
			if onMain {
				bad = bad.OnMainThread()
			}
			w.Schedule(bad)
			w.Schedule(MakeTask(0, func() { after.Add(1) }).Read(a))
			func() {
				defer func() {
					p, ok := recover().(*TaskPanic)
					if !ok || p.Task != "bad" || !errors.Is(p, errBoom) || !strings.Contains(string(p.Stack), "graph_test.go") {
						t.Errorf("Update panicked with %v", p)
					}
				}()
				w.Update(1)
			}()
			if ended.Load() != 1 {
				t.Error("Update did not wait for a task that was running")
			}
			if after.Load() != 0 {
				t.Error("a task that waited for the one that panicked ran")
			}
			boom = false
			w.Update(1)
			if after.Load() != 1 || ended.Load() != 2 {
				t.Error("the next frame is not whole")
			}
		})
	}
}

// t.FailNow in a task ends its goroutine; Update must not wait for it forever.
func TestTaskGoexit(t *testing.T) {
	w := MakeWorld()
	w.Schedule(MakeTask(0, func() { runtime.Goexit() }).Named("quits"))
	defer func() {
		if p, ok := recover().(*TaskPanic); !ok || p.Task != "quits" {
			t.Errorf("Update panicked with %v", p)
		}
	}()
	w.Update(1)
}

func namedForExplain() {}

func TestExplain(t *testing.T) {
	const pkg = "example.test/explain"
	uses := func(name string, read, write string) Task {
		var q usesQuery
		if read != "" {
			q = append(q, Access{Component: pkg + "." + read})
		}
		if write != "" {
			q = append(q, Access{Component: pkg + "." + write, Write: true})
		}
		return MakeTask(0, func() {}).Uses(q).Named(name)
	}
	w := MakeWorld()
	if got := w.Explain(); got != "" {
		t.Errorf("before the first frame: %q", got)
	}
	w.Schedule(uses("Input", "", "Keys").OnMainThread())
	w.Schedule(uses("Move", "Keys", "Pos"))
	w.Schedule(uses("Animate", "", "Sprite"))
	w.Schedule(uses("Hit", "Keys", "Pos")) // waits for Input through Move
	w.Schedule(MakeTask(0, namedForExplain))
	w.Update(1)
	want := `Input                (main thread) starts at once
Move                 <- Input (explain.Keys)
Animate              starts at once
Hit                  <- Move (explain.Pos)
ecs.namedForExplain  (alone) <- Animate <- Hit
`
	if got := w.Explain(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// The place of a task is where it was scheduled, not its phase: a task made
// before its system was added had the phase 0 and ran before every system.
func TestPhaseDoesNotOrderTasks(t *testing.T) {
	w := MakeWorld()
	var order []int
	for i, phase := range []int{2, 0, 1} {
		w.Schedule(MakeTask(phase, func() { order = append(order, i) }))
	}
	w.Update(1)
	if !slices.Equal(order, []int{0, 1, 2}) {
		t.Errorf("order %v, want that of Schedule", order)
	}
}

func BenchmarkWorldUpdate(b *testing.B) {
	for _, alone := range []bool{true, false} {
		b.Run(fmt.Sprintf("10tasks/alone=%v", alone), func(b *testing.B) {
			w := MakeWorld()
			for i := range 10 {
				task := MakeTask(0, func() {})
				if !alone {
					task = task.Block(ComponentTypeBase + TypeT(i%4))
				}
				w.Schedule(task)
			}
			b.ReportAllocs()
			for b.Loop() {
				w.Update(1)
			}
		})
	}
}
