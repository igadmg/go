// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// D114: a query of another package keeps its ecs:"read" fields read-only in
// plain .go files too, and tasks get their barriers from the queries.
func TestQueryReadFields(t *testing.T) {
	setGoEnv(t)
	root := tempDir(t)
	write := func(name, data string) {
		t.Helper()
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command(testGoCmd(), args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	// No ecs type here: Vel has no X_Type.
	write("phys/phys.go", "package phys\n\ntype Vel struct{ X int }\n\nfunc (v *Vel) Stop() { v.X = 0 }\n")
	write("move/move.gone", `package move

import (
	"ecs"

	"example.com/m/phys"
)

type Pos struct{ X int }

type Mover entity {
	Pos *Pos
	Vel *phys.Vel
}

type W world { Mover }

type MoveQuery query {
	Pos *Pos
	Vel *phys.Vel `+"`ecs:\"read\"`"+`
}

type LookQuery query {
	Vel *phys.Vel `+"`ecs:\"read\"`"+`
}

type BrakeQuery query {
	Vel *phys.Vel
}

func Move(q MoveQuery) { q.Pos.X += q.Vel.X }
`)
	const main = `package main

import (
	"ecs"
	"fmt"

	"example.com/m/move"
)

func main() {
	w := move.NewW()
	defer w.Destroy()
	m := w.Mover.Make()
	m.Vel.X = 2
	id := m.Id.GetWorld()

	var q ecs.TaskQueue
	q = q.Schedule(ecs.QueryTask(0, id, move.EachMoveQueryIn, move.Move))
	q = q.Schedule(ecs.QueryTask(0, id, move.EachLookQueryIn, func(q move.LookQuery) { _ = q.Vel.X }))
	q = q.Schedule(ecs.QueryTask(0, id, move.EachBrakeQueryIn, func(q move.BrakeQuery) { q.Vel.Stop() }))
	for batch := range q.BatchTasks() {
		fmt.Print(len(batch), " ")
	}
	for r := range move.EachMoveQueryIn(id) {
		move.Move(r)
	}
	fmt.Println(m.Pos.X)
}
`
	write("main.go", main)
	if out, err := run("run", "."); err != nil || strings.TrimSpace(out) != "2 1 2" {
		t.Fatalf("go run: %v\n%s\nwant the two readers together, then the writer", err, out)
	}

	write("main.go", strings.Replace(main, "		move.Move(r)\n", "		r.Pos.X = r.Vel.X\n		r.Vel.X = 1\n		r.Vel.Stop()\n", 1))
	out, err := run("build", "-o", os.DevNull, ".")
	for _, want := range []string{
		"main.go:26", "cannot assign through r.Vel: query MoveQuery only reads Vel",
		"main.go:27", "cannot call method Stop, which has a pointer receiver, on r.Vel",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the errors", want)
		}
	}
	if err == nil || strings.Contains(out, "main.go:25") {
		t.Errorf("go build: %v\n%s", err, out)
	}
}

// D130: a query field by value is a copy of the component, that of an entity of
// another package and that embedded in another component too. Tasks read it.
func TestQueryValueFields(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.27\n",
		"move/move.gone": valueQueries,
		"air/air.gone": `package air

import (
	"ecs"

	"example.com/m/move"
)

type Wind struct{ move.Vel }

type Leaf entity {
	Pos  *move.Pos
	Wind *Wind
}

type Bird entity {
	Pos *move.Pos
	Vel *move.Vel
}

type Air world {
	Leaf
	Bird
}
`,
		"air/air_test.go": `package air

import (
	"ecs"
	"testing"
	"time"

	"example.com/m/move"
)

func TestCopy(t *testing.T) {
	ecs.RunQueryRegistrations()
	w := NewAir()
	defer w.Destroy()
	leaf, bird := w.Leaf.Make(), w.Bird.Make()
	leaf.Wind.X, bird.Vel.X = 2, 3
	sum := 0
	for q := range ecs.QuerySeq[move.MoveQuery](w.EcsWorldId()) {
		leaf.Wind.X, bird.Vel.X = 5, 7
		sum += q.X()
		if p, ok := q.EcsFields()[1].(*move.Vel); !ok || p.X != q.Vel.X {
			t.Errorf("EcsFields()[1] = %v, want a pointer to the copy", q.EcsFields()[1])
		}
		leaf.Wind.X, bird.Vel.X = 2, 3
	}
	if sum != 5 {
		t.Errorf("the rows hold %d in all, want the 2+3 that were there when they were made", sum)
	}
}

func TestTasks(t *testing.T) {
	g := NewAir()
	defer g.Destroy()
	leaf, bird := g.Leaf.Make(), g.Bird.Make()
	leaf.Wind.X, bird.Vel.X = 2, 3

	var q ecs.TaskQueue
	id := g.EcsWorldId()
	q = q.Schedule(ecs.TaskOf(id, move.Move)).Schedule(ecs.TaskOf(id, move.Look)).Schedule(ecs.TaskOf(id, move.Brake))
	var batches []int
	for batch := range q.BatchTasks() {
		batches = append(batches, len(batch))
	}
	if len(batches) != 2 || batches[0] != 2 {
		t.Errorf("batches of %v tasks, want the two readers together, then the writer:\n%s", batches, q.Explain())
	}

	w := ecs.MakeWorldIn(id)
	w.Tasks(move.Move, ecs.Each(move.Step), move.Look, move.Brake)
	w.Update(time.Millisecond)
	if leaf.Pos.X != 4 || bird.Pos.X != 6 || leaf.Wind.X != 0 || bird.Vel.X != 0 {
		t.Errorf("positions %d, %d, speeds %d, %d; want 4, 6, 0, 0", leaf.Pos.X, bird.Pos.X, leaf.Wind.X, bird.Vel.X)
	}
}
`,
	}, "./...")
}

const valueQueries = `package move

import "ecs"

type Pos struct{ X int }

type Vel struct {
	X int ` + "`ecs:\"a\"`" + `
}

func (v *Vel) Stop() { v.X = 0 }

type MoveQuery query {
	Pos *Pos
	Vel Vel
}

type LookQuery query { Vel Vel }

type BrakeQuery query { Vel *Vel }

func Move(rows ecs.Rows[MoveQuery]) {
	for q := range rows.All() {
		add(q.Pos, q.Vel)
	}
}

func Step(q MoveQuery) { add(q.Pos, q.Vel) }

// add gets the copy: a pointer tagged ecs:"read" could not be passed.
func add(p *Pos, v Vel) { p.X += v.X }

func Look(ecs.Rows[LookQuery]) {}

func Brake(rows ecs.Rows[BrakeQuery]) {
	for q := range rows.All() {
		q.Vel.Stop()
	}
}
`

// D130: a write to the copy is an error in another package and in .go too.
func TestQueryValueWrites(t *testing.T) {
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.27\n",
		"move/move.gone": valueQueries,
		"main.go": `package main

import "example.com/m/move"

func main() {
	var q move.MoveQuery
	q.Pos = new(move.Pos)
	v := q.Vel
	v.X = 1
	q.Vel.X = 1
	q.Vel.Stop()
}
`,
	} {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(testGoCmd(), "build", "-o", os.DevNull, ".")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil || strings.Count(string(out), "main.go:") != 2 {
		t.Errorf("go build: %v, want two errors", err)
	}
	for _, want := range []string{
		"main.go:10", "cannot assign through q.Vel: query MoveQuery has a copy of Vel; to write the component, declare the field as a pointer",
		"main.go:11", "cannot call method Stop, which has a pointer receiver, on q.Vel",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q in the errors", want)
		}
	}
	if t.Failed() {
		t.Logf("%s", out)
	}
}
