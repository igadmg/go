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
