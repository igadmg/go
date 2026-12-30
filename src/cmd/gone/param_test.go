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

// testModule runs gone test args in a module of files.
func testModule(t *testing.T, files map[string]string, args ...string) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs go build")
	}
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range files {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := newFreshDriver(t, root, tempDir(t)).test(args); err != nil {
		t.Fatal(err)
	}
}

// D118: the parameters of a task say what it uses. The entities are of a
// package that the one with the queries does not know.
func TestTaskParameters(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"phys/phys.gone": `package phys

import "ecs"

type Place struct{ X int }

type Vel struct{ X int }

type Body struct {
	Place
	Mass int
}

type Window struct {
	ecs.MainThread
	Drawn int ` + "`ecs:\"dto\"`" + `
}

type Arrived struct {
	ecs.MetaTag ` + "`ecs:\"event\"`" + `
	X int
}

type MoveQuery query {
	Place *Place
	Vel   *Vel ` + "`ecs:\"read\"`" + `
}

type PlaceQuery query {
	Place *Place ` + "`ecs:\"read\"`" + `
}

// Nobody has a Ghost.
type Ghost struct{ X int }

type GhostQuery query { Ghost *Ghost }
`,
		"game/game.gone": `package game

import (
	"ecs"

	"example.com/m/phys"
)

type Input struct{ Speed int }

// Settings is a component that no entity of the world has.
type Settings struct{ N int }

type Score struct{ N int }

type Unit entity {
	Place *phys.Place
	Vel   *phys.Vel
}

type Truck entity {
	Body *phys.Body
	Vel  *phys.Vel
}

type Rock entity {
	Place *phys.Place
}

type Engine entity {
	ecs.MetaTag ` + "`ecs:\"rare\"`" + `
	Input  *Input
	Window *phys.Window ` + "`ecs:\"save\"`" + `
	Score  *Score
}

type W world {
	Unit
	Truck
	Rock
	Engine
	phys.Arrived
}
`,
		"game/game_test.go": `package game

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"ecs"
	"example.com/m/phys"
	"goex/gobex"
)

func goid() string {
	b := make([]byte, 64)
	return strings.Fields(string(b[:runtime.Stack(b, false)]))[1]
}

func readInput(in ecs.Write[Input]) { in.Get().Speed++ }

func move(units ecs.Rows[phys.MoveQuery], in ecs.Read[Input], out ecs.Send[phys.Arrived]) {
	for u := range units.All() {
		u.Place.X += u.Vel.X * in.Get().Speed
		if u.Place.X >= 10 {
			out.Send(phys.Arrived{X: u.Place.X})
		}
	}
}

func count(in ecs.Inbox[phys.Arrived], score ecs.Write[Score]) {
	for e := range in.All() {
		score.Get().N += e.X
	}
}

var drawnOn string

func draw(places ecs.Rows[phys.PlaceQuery], win ecs.Write[phys.Window]) {
	drawnOn = goid()
	for range places.All() {
		win.Get().Drawn++
	}
}

func ghosts(g ecs.Rows[phys.GhostQuery]) {
	for range g.All() {
		panic("a ghost")
	}
}

func alone() {}

func TestFrame(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	u, tr, r, e := w.Unit.Make(), w.Truck.Make(), w.Rock.Make(), w.Engine.Make()
	u.Vel.X, tr.Vel.X, r.Place.X = 1, 5, 7

	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(readInput, move, count, draw, ghosts, ecs.TaskOf(w.EcsWorldId(), alone).Named("Alone"))
	run.Update(1)
	run.Update(1)
	// The speed is 1, then 2: the unit is at 1 and 3, the truck at 5 and 15.
	if u.Place.X != 3 || tr.Body.X != 15 || r.Place.X != 7 {
		t.Errorf("places %d %d %d, want 3 15 7", u.Place.X, tr.Body.X, r.Place.X)
	}
	if e.Score.N != 15 {
		t.Errorf("score %d, want that of the truck, 15", e.Score.N)
	}
	if e.Window.Drawn != 6 || drawnOn != goid() {
		t.Errorf("drawn %d on %s, want 6 on the goroutine of Update, %s", e.Window.Drawn, drawnOn, goid())
	}
	want := ` + "`" + `game.readInput  starts at once
game.move       <- game.readInput (game.Input)
game.count      <- game.move (phys.Arrived)
game.draw       (main thread) <- game.move (phys.Place)
game.ghosts     (no entity has what phys.GhostQuery asks for) starts at once
Alone           (alone) <- game.count <- game.draw <- game.ghosts
` + "`" + `
	if got := run.Explain(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// At finds the entity whatever package and type it is of, and only a live
// one that has what the query asks for.
func TestAt(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	u, tr, r := w.Unit.Make(), w.Truck.Make(), w.Rock.Make()
	block := w.Unit.Make(3)
	u.Vel.X, tr.Vel.X = 1, 2
	gone := w.Unit.Make()
	goneId := gone.Id
	w.Unit.Free(gone)

	ecs.TaskOf(w.EcsWorldId(), func(rows ecs.Rows[phys.MoveQuery]) {
		if q, ok := rows.At(u.Ref().Id); !ok || q.Id != u.Id || q.Place != u.Place || q.Vel != u.Vel {
			t.Errorf("At(unit) = %v, %v", q, ok)
		}
		if q, ok := rows.At(tr.Id); !ok || q.Place != &tr.Body.Place {
			t.Errorf("At(truck) = %v, %v", q, ok)
		}
		if q, ok := rows.At(block.Id.Next()); !ok || q.Id != block.Id.Next() || q.Place == block.Place {
			t.Errorf("At(a member of a block) = %v, %v", q, ok)
		}
		for what, id := range map[string]ecs.Id{"a rock, which does not move": r.Id, "a freed unit": goneId, "no id": {}} {
			if q, ok := rows.At(id); ok {
				t.Errorf("At(%s) = %v", what, q)
			}
		}
		if n := testing.AllocsPerRun(100, func() { rows.At(u.Id) }); n != 0 {
			t.Errorf("At allocates %v times", n)
		}
	}).Run()
}

func panicOf(f func()) (msg string) {
	defer func() {
		if v := recover(); v != nil {
			msg = v.(string)
		}
	}()
	f()
	return ""
}

func TestSingle(t *testing.T) {
	w := NewW()
	id := w.EcsWorldId()
	task := ecs.TaskOf(id, func(in ecs.Read[Input], none ecs.Read[Settings]) {
		if _, ok := none.Load(); ok {
			t.Error("found Settings")
		}
		in.Get()
	})
	const missing = "ecs: no entity of the world game.W has a game.Input"
	if got := panicOf(task.Run); got != missing {
		t.Errorf("no Input: %q", got)
	}
	e := w.Engine.Make()
	if got := panicOf(task.Run); got != "" {
		t.Errorf("one Input: %q", got)
	}
	e2 := w.Engine.Make()
	if got := panicOf(task.Run); !strings.Contains(got, "several entities of the world game.W have a game.Input") {
		t.Errorf("two Inputs: %q", got)
	}
	w.Engine.Free(e)
	e2.Input.Speed = 42
	ecs.TaskOf(id, func(in ecs.Read[Input]) {
		if c := in.Get(); c.Speed != 42 {
			t.Errorf("the Input left is %v", c)
		}
	}).Run()

	// The same task, in the next world of the name.
	w.Destroy()
	if got := panicOf(task.Run); got != missing {
		t.Errorf("the world is gone: %q", got)
	}
	send := ecs.TaskOf(id, func(out ecs.Send[phys.Arrived]) { out.Send(phys.Arrived{}) })
	if got := panicOf(send.Run); !strings.Contains(got, "does not list the event phys.Arrived, or is not alive") {
		t.Errorf("Send to a world that is gone: %q", got)
	}
	w = NewW()
	defer w.Destroy()
	w.Engine.Make()
	if got := panicOf(task.Run); got != "" {
		t.Errorf("the next world: %q", got)
	}
	send.Run()
	if w.Arrived.Len() != 1 {
		t.Error("Send did not queue the event in the next world")
	}
}

// A component with a MainThread in it is saved like any other.
func TestMainThreadIsSaved(t *testing.T) {
	defer ecs.BetweenFrames()()
	var buf bytes.Buffer
	w := NewW()
	w.Engine.Make().Window.Drawn = 5
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	w = NewW()
	defer w.Destroy()
	if err := w.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatal(err)
	}
	ecs.TaskOf(w.EcsWorldId(), func(win ecs.Read[phys.Window]) {
		if win.Get().Drawn != 5 {
			t.Errorf("loaded %v", win.Get())
		}
	}).Run()
}
`,
	}, "./...")
}

// D121: a task makes and frees entities next to the tasks that walk them, and
// those below it see what it did.
func TestTaskCommands(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import "ecs"

type Pos struct{ X int }

type Fuse struct{ Left int }

type Base entity { Pos *Pos }

type Bullet entity {
	Base
	Fuse *Fuse
}

type Gun entity { Fuse *Fuse }

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type GunQuery query {
	Fuse *Fuse
	_    *Pos ` + "`ecs:\"absent\"`" + `
}

type W world {
	Base
	Bullet
	Gun
}
`,
		"game/game_test.go": `package game

import (
	"slices"
	"strings"
	"testing"

	"ecs"
)

var made ecs.Ref[Bullet]

func shoot(guns ecs.Rows[GunQuery], cmd ecs.Commands[Bullet]) {
	for g := range guns.All() {
		g.Fuse.Left--
		left := g.Fuse.Left
		cmd.Make(func(b Bullet) { b.Pos.X = left; made = b.Ref() })
	}
	cmd.Make(nil)
}

func count(n *[]int) func(ecs.Rows[PosQuery]) {
	return func(all ecs.Rows[PosQuery]) {
		*n = (*n)[:0]
		for p := range all.All() {
			*n = append(*n, p.Pos.X)
		}
	}
}

func TestFrame(t *testing.T) {
	ecs.DefaultFreeDelay = 0
	w := NewW()
	defer w.Destroy()
	w.Gun.Make().Fuse.Left = 10
	w.Gun.Make().Fuse.Left = 20
	first := w.Bullet.Make().Ref()

	var above, below, last []int
	cull := func(cmd ecs.Commands[Base]) { // of the base, twice, and a stale one
		cmd.Free(ecs.MakeRef[Base](first.Id))
		cmd.Free(ecs.MakeRef[Base](first.Id))
		cmd.Free(ecs.Ref[Base]{})
	}
	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(
		ecs.TaskOf(w.EcsWorldId(), count(&above)).Named("above"),
		shoot,
		ecs.TaskOf(w.EcsWorldId(), count(&below)).Named("below"),
		ecs.TaskOf(w.EcsWorldId(), cull).Named("cull"),
		ecs.TaskOf(w.EcsWorldId(), count(&last)).Named("last"),
	)
	run.Update(1)
	for _, c := range []struct {
		what      string
		got, want []int
	}{{"above", above, []int{0}}, {"below", below, []int{0, 9, 19, 0}}, {"last", last, []int{9, 19, 0}}} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: %v, want %v", c.what, c.got, c.want)
		}
	}
	if b, ok := made.Load(); !ok || b.Pos.X != 19 {
		t.Errorf("the last bullet: %v %v", b.Pos, ok)
	}
	want := ` + "`" + `above                         starts at once
game.shoot                    starts at once
game.shoot: Commands[game.Bullet]  <- above (game.Pos) <- game.shoot (game.Fuse)
below                         <- game.shoot: Commands[game.Bullet] (game.Pos)
cull                          starts at once
cull: Commands[game.Base]     <- below (game.Pos) <- cull
last                          <- cull: Commands[game.Base] (game.Pos)
` + "`" + `
	fields := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	if got := run.Explain(); fields(got) != fields(want) {
		t.Errorf("Explain:\n%s\nwant\n%s", got, want)
	}

	// Run carries the commands out too.
	n := w.Bullet.Len()
	ecs.TaskOf(w.EcsWorldId(), shoot).Run()
	if w.Bullet.Len() != n+3 {
		t.Errorf("%d bullets after Run, want %d", w.Bullet.Len(), n+3)
	}
}
`,
	}, "./...")
}

// D122: a component keeps a Handler, a task that finds that its event happened
// queues the call, and Dispatch makes it.
func TestTaskHandlers(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import "ecs"

type Press struct{ Key int }

type Button struct {
	Key     int
	OnPress ecs.Handler[Press]
}

type Label struct{ N int }

type ButtonEntity entity { Button *Button }

type LabelEntity entity { Label *Label }

type ButtonQuery query { Button *Button ` + "`ecs:\"read\"`" + ` }

type LabelQuery query { Label *Label }

type W world {
	ButtonEntity
	LabelEntity
}
`,
		"game/game_test.go": `package game

import (
	"strings"
	"testing"

	"ecs"
)

func press(keys ecs.Rows[ButtonQuery], calls ecs.Calls) {
	for b := range keys.All() {
		calls.Add(b.Id, b.Button.OnPress, Press{Key: b.Button.Key})
	}
}

func TestFrame(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	var buttons [4]ButtonEntity
	for i := range buttons {
		buttons[i] = w.ButtonEntity.Make()
		buttons[i].Button.Key = i + 1
	}
	label := w.LabelEntity.Make().Ref()
	closed := false
	// The first button closes the second; the third has the parameters of a
	// task; the last has no handler.
	buttons[0].Button.OnPress = ecs.On(func(Press) { w.ButtonEntity.Free(buttons[1]) })
	buttons[1].Button.OnPress = ecs.On(func(Press) { closed = true })
	buttons[2].Button.OnPress = ecs.OnTask[Press](func(e Press, labels ecs.Rows[LabelQuery], more ecs.Commands[LabelEntity]) {
		for l := range labels.All() {
			l.Label.N += e.Key
		}
		more.Make(func(l LabelEntity) { l.Label.N = 100 })
	})
	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(press, ecs.Dispatch)
	run.Update(1)
	if closed {
		t.Error("the handler of a freed button was called")
	}
	if n := label.Get().Label.N; n != 3 || w.LabelEntity.Len() != 2 {
		t.Errorf("label %d, %d labels, want 3 and 2", n, w.LabelEntity.Len())
	}
	run.Update(1)
	if n := label.Get().Label.N; n != 6 || w.LabelEntity.Len() != 3 {
		t.Errorf("label %d, %d labels, want 6 and 3", n, w.LabelEntity.Len())
	}
	if s := run.Explain(); !strings.Contains(s, "ecs.Dispatch  (alone) (main thread) <- game.press") {
		t.Error(s)
	}

	// The queue outlives a pack, which gives the owner another id.
	calls := ecs.CallsOf(w.EcsWorldId())
	n := 0
	count := ecs.On(func(Press) { n++ })
	calls.Add(buttons[2].Id, count, Press{})
	calls.Add(buttons[1].Id, count, Press{}) // freed
	func() {
		defer ecs.BetweenFrames()()
		ecs.PackWorlds()
	}()
	ecs.TaskOf(w.EcsWorldId(), ecs.Dispatch).Run()
	if n != 1 {
		t.Errorf("%d calls after a pack, want 1", n)
	}

	calls.Add(ecs.Id{}, count, Press{})
	w.Destroy()
	if calls.Len() != 0 {
		t.Error("the queue outlives its world")
	}
	w = NewW()
}
`,
	}, "./...")
}

// D123: with -tags ecscheck a task that uses, makes or frees an entity it said
// nothing of panics with its name.
func TestTaskChecks(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import "ecs"

type Pos struct{ X int }

type Fuse struct{ Left int }

type Bullet entity {
	Pos  *Pos
	Fuse *Fuse
}

type Gun entity { Fuse *Fuse }

type Rock entity { Pos *Pos }

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type W world {
	Bullet
	Gun
	Rock
}
`,
		"game/game_test.go": `package game

import (
	"errors"
	"strings"
	"testing"

	"ecs"
)

func TestChecks(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	id := w.EcsWorldId()
	bullet, gun := w.Bullet.Make().Ref(), w.Gun.Make().Ref()
	block := w.Gun.Make(4).Ref()
	type rows = ecs.Rows[PosQuery]
	for _, c := range []struct {
		what string
		task ecs.Task
		want string
	}{
		{"a Ref to what the query walks", ecs.TaskOf(id, func(rows) { bullet.Get() }), ""},
		{"a Ref to something else", ecs.TaskOf(id, func(rows) { gun.Get() }), "uses a game.Gun, and"},
		{"IsValid", ecs.TaskOf(id, func(rows) { gun.IsValid() }), "uses a game.Gun, and"},
		{"a block", ecs.TaskOf(id, func(rows) { block.Get() }), "uses a game.Gun, and"},
		{"a loop", ecs.TaskOf(id, func(rows) { for range w.Gun.Enum() { break } }), "uses a game.Gun, and"},
		{"Len of another", ecs.TaskOf(id, func(rows) { w.Rock.Make() }), "makes or frees a game.Rock, and does not say so: take an ecs.Commands[game.Rock]"},
		{"Make of a block", ecs.TaskOf(id, func(rows) { w.Rock.Make(2) }), "makes or frees a game.Rock"},
		{"Free", ecs.TaskOf(id, func(rows) { w.Bullet.Free(bullet.Get()) }), "makes or frees a game.Bullet"},
		{"Dispose", ecs.TaskOf(id, func(rows) { bullet.Dispose() }), "makes or frees a game.Bullet"},
		{"Reset", ecs.TaskOf(id, func(rows) { w.Rock.Reset() }), "makes or frees a game.Rock"},
		{"Block", ecs.TaskOf(id, func(rows) { w.Rock.Make() }).BlockType(Rock_Type), ""},
		{"Block, and a Ref", ecs.TaskOf(id, func(rows) { gun.Get() }).BlockType(Rock_Type), "uses a game.Gun, and"},
		{"a wall", ecs.MakeTask(0, func() { w.Rock.Make(); gun.Get() }).WallBlock(EcsPackage.Id), ""},
		{"a wall to read", ecs.MakeTask(0, func() { w.Rock.Make() }).WallRead(EcsPackage.Id), "makes or frees a game.Rock"},
		{"alone", ecs.TaskOf(id, func(rows) { w.Rock.Make(); gun.Get() }).Alone(), ""},
		{"no barriers", ecs.TaskOf(id, func() { w.Rock.Make(); gun.Get() }), ""},
		{"Commands", ecs.TaskOf(id, func(c ecs.Commands[Rock]) { c.Make(nil) }), ""},
		{"init of Commands", ecs.TaskOf(id, func(c ecs.Commands[Rock]) { c.Make(func(Rock) { gun.Get() }) }), "uses a game.Gun, and"},
		{"a goroutine", ecs.TaskOf(id, func(rows) {
			var v any
			done := make(chan bool)
			go func() {
				defer close(done)
				defer func() { v = recover() }()
				gun.Get()
			}()
			<-done
			if v != nil {
				panic(v)
			}
		}), "uses a game.Gun, and"},
		{"a handler", ecs.TaskOf(id, func(calls ecs.Calls) {
			calls.Add(ecs.Id{}, ecs.On(func(int) { gun.Get(); w.Rock.Make() }), 1)
		}), ""},
	} {
		run := ecs.MakeWorldIn(id)
		run.Tasks(c.task.Named("culprit"), ecs.Dispatch)
		var got string
		func() {
			defer func() {
				if err, _ := recover().(error); err != nil {
					var p *ecs.TaskPanic
					errors.As(err, &p)
					got = p.Value.(string)
				}
			}()
			run.Update(1)
		}()
		if !checked {
			c.want = ""
		}
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || got != "" && !strings.Contains(got, "culprit") {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
		if !bullet.IsValid() {
			bullet = w.Bullet.Make().Ref()
		}
	}
}
`,
		"game/on_test.go":  "//go:build ecscheck\n\npackage game\n\nconst checked = true\n",
		"game/off_test.go": "//go:build !ecscheck\n\npackage game\n\nconst checked = false\n",
	}
	t.Run("on", func(t *testing.T) { testModule(t, files, "-tags", "ecscheck", "./...") })
	t.Run("off", func(t *testing.T) { testModule(t, files, "./...") })
}

// D124: a function of one row is called for several rows at a time, and what
// comes of it is what comes of one row after another.
func TestTaskEach(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"phys/phys.gone": `package phys

import "ecs"

type Pos struct{ X, Y int }

type Vel struct{ X int }

type Goal struct{ Pos }

type MoveQuery query {
	Pos *Pos
	Vel *Vel ` + "`ecs:\"read\"`" + `
}

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type VelQuery query { Vel *Vel ` + "`ecs:\"read\"`" + ` }

type VelWrite query { Vel *Vel }

type AnyQuery query { Pos *Pos ` + "`ecs:\"read, optional\"`" + ` }
`,
		"game/game.gone": `package game

import (
	"ecs"
	"example.com/m/phys"
)

type Unit entity {
	Pos *phys.Pos
	Vel *phys.Vel
}

type Rock entity {
	Vel *phys.Vel
	Pos *phys.Pos
	Big *Big
}

type Shot entity { Goal *phys.Goal }

type Input entity { Speed *Speed }

type Speed struct{ N int }

type Big struct{ Data [300]byte }

type Screen struct {
	ecs.MainThread
	N int
}

type Window entity { Screen *Screen }

type Moved struct {
	ecs.MetaTag ` + "`ecs:\"event\"`" + `
	N int
}

type W world {
	Unit
	Rock
	Shot
	Input
	Window
	Moved
}

// W2 is W again. A world gives the numbers and generations of the one before
// it on, so the runs that are compared are in the same places of two worlds.
type W2 world {
	Unit
	Rock
	Shot
	Input
	Window
	Moved
}
`,
		"game/game_test.go": `package game

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"ecs"
	"example.com/m/phys"
)


var slow = 0

// work takes some time, for the walk to be worth splitting.
func work() {
	for i := 0; i < slow; i++ {
		if i%97 == 98 {
			runtime.Gosched()
		}
	}
}

func move(m phys.MoveQuery, in ecs.Read[Speed], out ecs.Send[Moved], cmd ecs.Commands[Shot]) {
	work()
	m.Pos.X += m.Vel.X * in.Get().N
	m.Pos.Y++
	if m.Pos.X%7 == 0 {
		out.Send(Moved{N: int(m.Id.GetId())})
	}
	if x := m.Pos.X; x%11 == 0 {
		cmd.Make(func(s Shot) { s.Goal.X = x })
	}
}

// play runs frames in a world made at random by seed.
func play(seed uint64, frames int, each bool) (out string, n int) {
	r := rand.New(rand.NewPCG(seed, 1))
	if each {
		w := NewW2()
		defer w.Destroy()
		return playIn(r, w.EcsWorldId(), &w.Unit, &w.Rock, &w.Shot, &w.Input, frames, each)
	}
	w := NewW()
	defer w.Destroy()
	return playIn(r, w.EcsWorldId(), &w.Unit, &w.Rock, &w.Shot, &w.Input, frames, each)
}

func playIn(r *rand.Rand, id ecs.WorldT, unit *UnitStorage, rock *RockStorage, shot *ShotStorage, input *InputStorage, frames int, each bool) (out string, n int) {
	input.Make().Speed.N = 3
	for range 3 {
		var units []Unit
		for range 50 + r.IntN(300) {
			u := unit.Make()
			u.Pos.X, u.Vel.X = r.IntN(100), r.IntN(10)
			units = append(units, u)
			o := rock.Make()
			o.Vel.X = units[len(units)/2].Vel.X
		}
		for i, u := range units {
			if i%5 == 3 {
				unit.Free(u)
			}
		}
		b := unit.Make(1 + r.IntN(400))
		rock.Make(1 + r.IntN(100))
		if r.IntN(2) == 0 {
			unit.Free(b)
		}
	}
	var log []string
	run := ecs.MakeWorldIn(id)
	var task any = ecs.Each3(move)
	if !each {
		task = func(rows ecs.Rows[phys.MoveQuery], in ecs.Read[Speed], out ecs.Send[Moved], cmd ecs.Commands[Shot]) {
			for m := range rows.All() {
				move(m, in, out, cmd)
			}
		}
	}
	run.Tasks(task, func(in ecs.Inbox[Moved]) {
		for m := range in.All() {
			log = append(log, fmt.Sprint(m.N))
		}
	})
	for range frames {
		run.Update(time.Millisecond)
	}
	for u := range unit.Enum() {
		log = append(log, fmt.Sprint(u.Id.GetId(), *u.Pos))
	}
	for u := range rock.Enum() {
		log = append(log, fmt.Sprint(u.Id.GetId(), *u.Pos))
	}
	for s := range shot.Enum() {
		log = append(log, fmt.Sprint(s.Id.GetId(), s.Goal.X))
	}
	return strings.Join(log, "\n"), len(log)
}

func TestSame(t *testing.T) {
	slow = 2000
	defer func() { slow = 0 }()
	for seed := range uint64(6) {
		want, n := play(seed, 8, false)
		got, _ := play(seed, 8, true)
		if got != want || n < 500 {
			t.Errorf("seed %d: another result (%d lines)", seed, n)
		}
	}
}

func goid() string {
	b := make([]byte, 64)
	return strings.Fields(string(b[:runtime.Stack(b, false)]))[1]
}

// Whether a walk is split, seen from the goroutines the rows are on.
func TestSplit(t *testing.T) {
	if runtime.GOMAXPROCS(0) == 1 {
		t.Skip("one thread")
	}
	w := NewW()
	defer w.Destroy()
	w.Unit.Make(1000)
	w.Window.Make()
	on := func(task func(func(phys.MoveQuery)) ecs.Task) int {
		ids := make(chan string, 1000)
		run := ecs.MakeWorldIn(w.EcsWorldId())
		run.Tasks(task(func(m phys.MoveQuery) { work(); ids <- goid() }))
		seen := map[string]bool{}
		for range 20 {
			clear(seen)
			run.Update(1)
			for range 1000 {
				seen[<-ids] = true
			}
		}
		return len(seen)
	}
	each := func(f func(phys.MoveQuery)) ecs.Task { return ecs.TaskOf(w.EcsWorldId(), ecs.Each(f)) }

	slow = 20000
	defer func() { slow = 0 }()
	if n := on(each); n < 2 {
		t.Errorf("a long walk was on %d goroutines", n)
	}
	if n := on(func(f func(phys.MoveQuery)) ecs.Task { return each(f).OnMainThread() }); n != 1 {
		t.Errorf("a walk of the main thread was on %d goroutines", n)
	}
	if n := on(func(f func(phys.MoveQuery)) ecs.Task {
		return ecs.TaskOf(w.EcsWorldId(), ecs.Each1(func(m phys.MoveQuery, _ ecs.Read[Screen]) { f(m) }))
	}); n != 1 {
		t.Errorf("a walk with a component of the main thread was on %d goroutines", n)
	}
}

func explode(m phys.MoveQuery) {
	work()
	if m.Pos.X == 1 {
		panic("boom")
	}
}

func TestPanic(t *testing.T) {
	slow = 20000
	defer func() { slow = 0 }()
	w := NewW()
	defer w.Destroy()
	w.Unit.Make(1000)
	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(ecs.Each(explode))
	for range 5 {
		run.Update(1)
	}
	i := 0
	for u := range w.Unit.Enum() {
		if i++; i == 700 {
			u.Pos.X = 1
		}
	}
	defer func() {
		err, _ := recover().(error)
		var p *ecs.TaskPanic
		if !errors.As(err, &p) || p.Task != "game.explode" || p.Value != "boom" || !strings.Contains(string(p.Stack), "game.explode(") {
			t.Errorf("panicked with %v", err)
		}
	}()
	run.Update(1)
}

func TestRejects(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	for want, fn := range map[string]any{
		"":                               ecs.Each1(func(phys.VelQuery, ecs.Rows[phys.PosQuery]) {}),
		"parameter 2 of game.TestRejects.func2 is ecs.Write[": ecs.Each1(func(phys.MoveQuery, ecs.Write[Speed]) {}),
		"is ecs.Inbox[":                  ecs.Each1(func(phys.MoveQuery, ecs.Inbox[Moved]) {}),
		"is ecs.Calls,":                  ecs.Each2(func(phys.MoveQuery, ecs.Send[Moved], ecs.Calls) {}),
		"parameter 3 of game.TestRejects.func5 is int": ecs.Each2(func(phys.MoveQuery, ecs.Send[Moved], int) {}),
		"uses the phys.Pos of other rows": ecs.Each1(func(phys.MoveQuery, ecs.Rows[phys.PosQuery]) {}),
		"uses the phys.Vel of other rows": ecs.Each1(func(phys.VelQuery, ecs.Rows[phys.VelWrite]) {}),
		"writes a phys.Vel for several":   ecs.Each1(func(phys.PosQuery, ecs.Rows[phys.VelWrite]) {}),
		" of other rows, which":           ecs.Each1(func(phys.MoveQuery, ecs.Rows[phys.AnyQuery]) {}),
	} {
		got := ""
		func() {
			defer func() {
				if v := recover(); v != nil {
					got = v.(string)
				}
			}()
			ecs.TaskOf(w.EcsWorldId(), fn)
		}()
		if (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Every way to cut the storage gives its entities once, in order.
func TestParts(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	for range 100 {
		w.Unit.Make()
	}
	var blocks []Unit
	for i := range 6 {
		blocks = append(blocks, w.Unit.Make(1+i*13))
	}
	w.Unit.Free(blocks[2])
	n := 0
	for u := range w.Unit.Enum() {
		if n++; n%9 == 0 && n < 100 {
			w.Unit.Free(u)
		}
	}
	var all []ecs.Id
	for u := range w.Unit.Enum() {
		all = append(all, u.Id)
		u.Pos.Y = int(u.Id.GetId())
	}
	const end = 2000 // the states grow with a margin
	for size := 1; size < end; size = size*3/2 + 1 {
		var got []ecs.Id
		for from := 0; from < end; from += size {
			for u := range w.Unit.EnumPart(ecs.Part{From: from, To: from + size}) {
				got = append(got, u.Id)
				if u.Pos.Y != int(u.Id.GetId()) {
					t.Fatalf("size %d: the Pos of another entity", size)
				}
			}
		}
		if !slices.Equal(got, all) {
			t.Errorf("parts of %d: %d entities, want %d", size, len(got), len(all))
		}
	}
	for u := range w.Unit.EnumPart(ecs.Part{From: 1, To: end}) {
		if u.Id == blocks[4].Id {
			break
		}
	}
	w.Unit.Free(blocks[4]) // no loop is in it
}
`,
	}, "./...")
}

// The generated code calls a package main "main", but its test is compiled
// under the import path. The parameters have to find their components there
// too, and conflict with the queries that name the same ones.
func TestTaskParametersOfMain(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"prog/main.gone": `package main

import "ecs"

type Pos struct{ X int }

type Moved struct {
	ecs.MetaTag ` + "`ecs:\"event\"`" + `
	X int
}

type Unit entity { Pos *Pos }

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type Game world {
	Unit
	Moved
}

func main() {}
`,
		"prog/main_test.go": `package main

import (
	"ecs"
	"testing"
	"time"
)

func TestFrame(t *testing.T) {
	g := NewGame()
	defer g.Destroy()
	g.Unit.Make()
	w := ecs.MakeWorldIn(g.EcsWorldId())
	var rows, sent []int
	w.Tasks(
		func(p ecs.Write[Pos], out ecs.Send[Moved]) {
			time.Sleep(20 * time.Millisecond)
			p.Get().X++
			out.Send(Moved{X: p.Get().X})
		},
		func(units ecs.Rows[PosQuery]) {
			for u := range units.All() {
				rows = append(rows, u.Pos.X)
			}
		},
		func(in ecs.Inbox[Moved]) {
			for e := range in.All() {
				sent = append(sent, e.X)
			}
		},
	)
	for range 2 {
		w.Update(time.Millisecond)
	}
	if len(rows) != 2 || rows[0] != 1 || rows[1] != 2 || len(sent) != 2 || sent[1] != 2 {
		t.Errorf("the rows are %v and the events %v, want [1 2]:\n%s", rows, sent, w.Explain())
	}
}
`,
	}, "./...")
}

// D135: ecs.Rows finds the entities of a package that the one of the query
// imports, and in a program built without the query phase it says so.
func TestRowsOfImportedEntities(t *testing.T) {
	const eng = `package eng

import "ecs"

type HP struct{ V int }

type Unit entity { HP *HP }

type Hero entity { Unit }

type Rock entity { Mass *Mass }

type Mass struct{ V int }

type Eng world {
	Unit
	Hero
	Rock
}

func New() (*Eng, ecs.WorldT) {
	w := NewEng()
	return w, w.EcsWorldId()
}
`
	const game = `package main

import (
	"ecs"
	"fmt"
	"os"
	"time"

	"example.com/m/eng"
)

type Tree entity { HP *eng.HP }

type HPQuery query { HP *eng.HP }

type NoneQuery query { None *None }

type None struct{ V int }

func sum(rows ecs.Rows[HPQuery]) {
	n := 0
	for q := range rows.All() {
		n += q.HP.V
		if at, ok := rows.At(q.Id); !ok || at.HP != q.HP {
			fmt.Println("At:", ok)
		}
	}
	fmt.Println("sum", n)
}

func nothing(rows ecs.Rows[NoneQuery]) {
	for range rows.All() {
		fmt.Println("a row of None")
	}
}

func main() {
	w, id := eng.New()
	defer w.Destroy()
	unit := w.Unit.Make()
	unit.HP.V = 1
	w.Hero.Make().HP.V = 2
	w.Rock.Make()
	run := ecs.MakeWorldIn(id)
	run.Tasks(nothing)
	if len(os.Args) > 1 {
		run.Tasks(sum)
	}
	run.Update(time.Millisecond)
	unit.Ref().Dispose()
	run.Update(time.Millisecond)
}
`
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.27\n",
		"eng/eng.gone":   eng,
		"game/game.gone": game,
	} {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(exe string, args ...string) (string, error) {
		out, err := exec.Command(exe, args...).CombinedOutput()
		return string(out), err
	}

	cmd := exec.Command(testGoCmd(), "build", "-o", "plain"+exeSuffix(), "./game")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	plain := filepath.Join(root, "plain"+exeSuffix())
	if out, err := run(plain); err != nil || out != "" {
		t.Errorf("go build, a query that finds nothing: %v\n%s", err, out)
	}
	const want = "main.sum asks for the rows of main.HPQuery, but the program was built without the global query phase, which finds them in example.com/m/eng.Hero, example.com/m/eng.Unit: build it with gone"
	if out, err := run(plain, "sum"); err == nil || !strings.Contains(out, want) {
		t.Errorf("go build: %v, no %q in\n%s", err, want, out)
	}

	full := filepath.Join(root, "full"+exeSuffix())
	if err := newFreshDriver(t, root, tempDir(t)).build([]string{"-o", full, "./game"}); err != nil {
		t.Fatal(err)
	}
	if out, err := run(full, "sum"); err != nil || strings.TrimSpace(out) != "sum 3\nsum 2" {
		t.Errorf("gone build: %v\n%s\nwant sum 3 and, without the unit, sum 2", err, out)
	}
}

// D137: Commands.Dispose frees an entity with what it owns. The hook OnDispose may
// touch anything, so it waits for the end of the frame.
func TestTaskCommandsDispose(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import "ecs"

type Pos struct{ X int }

type Hold struct{ Mesh ecs.Ref[Mesh] }

type Data struct{ N int }

type Mesh entity { Data *Data }

type Unit entity {
	Pos  *Pos
	Hold *Hold
}

type Boss entity { Unit }

type Crate entity { Data *Data }

// freeAny is Free where the compiler does not know the entity.
func freeAny[T ecs.Entity[T]](c ecs.Commands[T], r ecs.Ref[T]) { c.Free(r) }

func (c Crate) OnDispose() { log = append(log, c.Data.N) }

var log []int

func (u Unit) OnDispose() {
	log = append(log, u.Pos.X)
	if u.Pos.X < 0 {
		panic("boom")
	}
	u.Hold.Mesh.Dispose()
}

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type W world {
	Mesh
	Unit
	Boss
	Crate
}
`,
		"game/game_test.go": `package game

import (
	"errors"
	"slices"
	"testing"
	"time"

	"ecs"
)

func makeCrate(w *W, n int) ecs.Ref[Crate] {
	c := w.Crate.Make()
	c.Data.N = n
	return c.Ref()
}

func makeUnit(w *W, x int) Unit {
	u := w.Unit.Make()
	u.Pos.X = x
	u.Hold.Mesh = w.Mesh.Make().Ref()
	return u
}

func Test(t *testing.T) {
	ecs.DefaultFreeDelay = 0
	w := NewW()
	defer w.Destroy()
	id := w.EcsWorldId()
	check := func(what string, units, meshes int, want ...int) {
		t.Helper()
		if w.Unit.Len()+w.Boss.Len() != units || w.Mesh.Len() != meshes || !slices.Equal(log, want) {
			t.Errorf("%s: %d units, %d meshes, Dispose of %v, want %d, %d, %v", what, w.Unit.Len()+w.Boss.Len(), w.Mesh.Len(), log, units, meshes, want)
		}
		log = nil
	}

	a, b, lone := makeUnit(w, 1).Ref(), makeUnit(w, 2).Ref(), w.Mesh.Make().Ref()
	boss := w.Boss.Make()
	boss.Pos.X = 4
	boss.Hold.Mesh = w.Mesh.Make().Ref()
	bossRef := ecs.MakeRef[Unit](boss.Ref().Id)

	// The entities are there until all tasks have ended, and gone in the
	// processes. The order is that of the list, whatever ran first.
	seen, inProcess := 0, -1
	run := ecs.MakeWorldIn(id)
	frame := 0
	run.Tasks(
		func(units ecs.Commands[Unit], _ ecs.Rows[PosQuery]) {
			if frame == 1 {
				time.Sleep(5 * time.Millisecond)
				units.Dispose(bossRef)
				units.Dispose(a)
				units.Dispose(a)
				units.Dispose(ecs.Ref[Unit]{})
			}
		},
		func(units ecs.Commands[Unit], meshes ecs.Commands[Mesh]) {
			if frame == 1 {
				units.Dispose(b)
				meshes.Free(lone) // it has no OnDispose
			}
		},
		func(rows ecs.Rows[PosQuery]) {
			seen = 0
			for range rows.All() {
				seen++
			}
		},
	)
	run.Go(func(wait func(time.Duration) bool) {
		for wait(0) {
			if frame == 1 {
				inProcess = w.Unit.Len() + w.Boss.Len()
			}
		}
	})
	run.Update(1)
	check("nothing asked", 3, 4)
	frame = 1
	run.Update(1)
	check("a frame", 0, 0, 4, 1, 2)
	if seen != 3 || inProcess != 0 {
		t.Errorf("a task below sees %d units, a process %d, want 3 and 0", seen, inProcess)
	}
	frame = 2
	run.Update(1)
	check("the next frame", 0, 0)
	run.Dispose()

	// Every row of a walk in several parts.
	for i := range 3000 {
		makeUnit(w, i)
	}
	run = ecs.MakeWorldIn(id)
	kill := false
	run.Tasks(ecs.Each1(func(p PosQuery, units ecs.Commands[Unit]) {
		if kill {
			units.Dispose(ecs.MakeRef[Unit](p.Id))
			return
		}
		n := p.Pos.X
		for i := range 2000 { // for the walk to be split
			n = n*31 + i
		}
		if n == 1 {
			units.Dispose(ecs.Ref[Unit]{})
		}
	}))
	for range 5 {
		run.Update(1)
	}
	kill = true
	var rows []int
	for u := range w.Unit.Enum() {
		rows = append(rows, u.Pos.X)
	}
	run.Update(1)
	if len(log) != 3000 || !slices.Equal(log, rows) || w.Unit.Len() != 0 || w.Mesh.Len() != 0 {
		t.Errorf("Each: Dispose of %d units, in the order of the rows: %v; %d units and %d meshes left", len(log), slices.Equal(log, rows), w.Unit.Len(), w.Mesh.Len())
	}
	log = nil

	// Without a frame.
	free := func(ref ecs.Ref[Unit]) func(ecs.Commands[Unit]) {
		return func(units ecs.Commands[Unit]) { units.Dispose(ref) }
	}
	ecs.TaskOf(id, free(makeUnit(w, 5).Ref())).Run()
	check("Run", 0, 0, 5)
	u := makeUnit(w, 6)
	ecs.CallsOf(id).Add(u.Id, ecs.OnTask[int](func(_ int, units ecs.Commands[Unit]) { units.Dispose(u.Ref()) }), 0)
	ecs.TaskOf(id, ecs.Dispatch).Run()
	check("Dispatch", 0, 0, 6)

	// Two parameters: the order is that of the calls, not of the parameters.
	mixed := func(from int) func(ecs.Commands[Unit], ecs.Commands[Crate]) {
		u1, u2 := makeUnit(w, from+1).Ref(), makeUnit(w, from+3).Ref()
		c1, c2, c3 := makeCrate(w, from), makeCrate(w, from+2), makeCrate(w, from+4)
		return func(units ecs.Commands[Unit], crates ecs.Commands[Crate]) {
			crates.Dispose(c1)
			units.Dispose(u1)
			crates.Dispose(c2)
			units.Dispose(u2)
			crates.Dispose(c3)
		}
	}
	run = ecs.MakeWorldIn(id)
	run.Tasks(mixed(10), mixed(20))
	run.Update(1)
	run.Update(1) // the refs are gone
	check("two parameters", 0, 0, 10, 11, 12, 13, 14, 20, 21, 22, 23, 24)
	ecs.TaskOf(id, mixed(30)).Run()
	check("two parameters, Run", 0, 0, 30, 31, 32, 33, 34)
	both := mixed(40)
	ecs.CallsOf(id).Add(w.Mesh.Make().Id, ecs.OnTask[int](func(_ int, units ecs.Commands[Unit], crates ecs.Commands[Crate]) { both(units, crates) }), 0)
	ecs.TaskOf(id, ecs.Dispatch).Run()
	check("two parameters, Dispatch", 0, 1, 40, 41, 42, 43, 44)
	w.Mesh.Reset()

	// So it is in a walk in several parts.
	crates := make([]ecs.Ref[Crate], 3000)
	for i := range crates {
		makeUnit(w, i)
		crates[i] = makeCrate(w, -i-1)
	}
	var want []int
	for u := range w.Unit.Enum() {
		want = append(want, u.Pos.X, -u.Pos.X-1)
	}
	run = ecs.MakeWorldIn(id)
	kill = false
	run.Tasks(ecs.Each2(func(p PosQuery, cs ecs.Commands[Crate], units ecs.Commands[Unit]) {
		if kill {
			units.Dispose(ecs.MakeRef[Unit](p.Id))
			cs.Dispose(crates[p.Pos.X])
			return
		}
		n := p.Pos.X
		for i := range 2000 {
			n = n*31 + i
		}
		if n == 1 {
			units.Dispose(ecs.Ref[Unit]{})
		}
	}))
	for range 5 {
		run.Update(1)
	}
	kill = true
	run.Update(1)
	if !slices.Equal(log, want) || w.Unit.Len() != 0 || w.Crate.Len() != 0 {
		t.Errorf("Each2: Dispose of %d entities, in the order of the calls: %v; %d units and %d crates left", len(log), slices.Equal(log, want), w.Unit.Len(), w.Crate.Len())
	}
	log = nil

	// A panic names the task. What a frame that panicked was asked is
	// forgotten: its entities are still there.
	update := func(tasks ...any) (p *ecs.TaskPanic) {
		run := ecs.MakeWorldIn(id)
		run.Tasks(tasks...)
		defer func() {
			err, _ := recover().(error)
			errors.As(err, &p)
		}()
		run.Update(1)
		return nil
	}
	bad := makeUnit(w, -1)
	if p := update(ecs.TaskOf(id, free(bad.Ref())).Named("culprit")); p == nil || p.Task != "culprit" || p.Value != "boom" {
		t.Errorf("a Dispose that panics: %v", p)
	}
	check("a panic of Dispose", 1, 1, -1)
	bad.Pos.X = 7
	if p := update(free(bad.Ref()), func(ecs.Rows[PosQuery]) { panic("other") }); p == nil || p.Value != "other" {
		t.Errorf("a task that panics: %v", p)
	}
	check("a panic of a task", 1, 1)

	// Free would leave what the entity owns: that of T, or of its base. Where T is
	// known the compiler says so (TestFreeOfOwner).
	const refused = " has the hook OnDispose, which Free does not call: use Commands.Dispose"
	for name, task := range map[string]any{
		"game.Unit": func(units ecs.Commands[Unit]) { freeAny(units, bad.Ref()) },
		"game.Boss": func(units ecs.Commands[Boss]) { freeAny(units, ecs.Ref[Boss]{}) },
	} {
		if p := update(task); p == nil || p.Value != "ecs: Commands.Free: "+name+refused {
			t.Errorf("Free of a %s: %v", name, p)
		}
	}
	check("a refused Free", 1, 1)
}
`,
	}
	t.Run("on", func(t *testing.T) { testModule(t, files, "-tags", "ecscheck", "./...") })
	t.Run("off", func(t *testing.T) { testModule(t, files, "./...") })
}

// D138: a ref to a base reaches the hooks of Dispose, Store and Restore of the entity
// itself, which may be of a package that the base does not know.
func TestLifecycleThroughBase(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"ui/ui.gone": `package ui

import "ecs"

type Pos struct{ X int }

type View entity { Pos *Pos }

type Group entity { View }

var Log []string

func (v View) OnDispose() { Log = append(Log, "View.Dispose") }

func (v View) OnStore() { Log = append(Log, "View.Store") }

func (v View) OnRestore() { Log = append(Log, "View.Restore") }

type Bare entity { Size *Size }

type Size struct{ W int }

var _ ecs.Id
`,
		"game/game.gone": `package game

import (
	"ecs"

	"example.com/m/ui"
)

type Res struct{ N int }

type Button entity {
	ui.View
	Res *Res
}

type Icon entity {
	ui.Bare
	Res *Res
}

func (b Button) OnDispose() {
	ui.Log = append(ui.Log, "Button.Dispose")
	b.Res.N++
	if again {
		b.Dispose()
	}
	b.View.OnDispose()
}

func (b Button) DisposeTransient() { ui.Log = append(ui.Log, "Button.DisposeTransient") }

func (b Button) DisposePersistent() { ui.Log = append(ui.Log, "Button.DisposePersistent") }

func (b Button) OnStore() {
	ui.Log = append(ui.Log, "Button.Store")
	b.View.OnStore()
}

func (b Button) ConstructTransient(ecs.ReentrySet) { ui.Log = append(ui.Log, "Button.ConstructTransient") }

func (b Button) InitTransient(ecs.ReentrySet) { ui.Log = append(ui.Log, "Button.InitTransient") }

func (i Icon) OnDispose() { ui.Log = append(ui.Log, "Icon.Dispose") }

var again bool // Button.OnDispose calls Dispose of the entity

type W world {
	ui.View
	ui.Group
	ui.Bare
	Button
	Icon
}
`,
		"game/game_test.go": `package game

import (
	"errors"
	"slices"
	"testing"

	"ecs"

	"example.com/m/ui"
)

func Test(t *testing.T) {
	ecs.DefaultFreeDelay = 0
	w := NewW()
	defer w.Destroy()
	id := w.EcsWorldId()
	check := func(what string, left int, want ...string) {
		t.Helper()
		if n := w.View.Len() + w.Group.Len() + w.Bare.Len() + w.Button.Len() + w.Icon.Len(); n != left || !slices.Equal(ui.Log, want) {
			t.Errorf("%s: %d entities, called %v, want %d and %v", what, n, ui.Log, left, want)
		}
		ui.Log = nil
	}

	w.Button.Make().Ref().Dispose()
	check("Dispose", 0, "Button.Dispose", "View.Dispose")
	r := ecs.MakeRef[ui.View](w.Button.Make().Id)
	stale := r
	if r = r.Dispose(); !r.Id.IsNull() || stale.IsValid() {
		t.Error("Dispose of a base keeps the entity")
	}
	check("Dispose of a base", 0, "Button.Dispose", "View.Dispose")
	stale.Dispose()
	check("Dispose of a stale ref", 0)
	ecs.MakeRef[ui.View](w.Group.Make().Id).Dispose()
	check("Dispose of an entity without its own", 0, "View.Dispose")
	ecs.MakeRef[ui.Bare](w.Icon.Make().Id).Dispose()
	check("Dispose that the base has not", 0, "Icon.Dispose")

	// Dispose of an entity is that of a ref to it, through a value of its base
	// and through an interface too (D152).
	w.Button.Make().Dispose()
	check("Dispose of an entity", 0, "Button.Dispose", "View.Dispose")
	w.Button.Make().View.Dispose()
	check("Dispose of the base of an entity", 0, "Button.Dispose", "View.Dispose")
	var any ecs.IsDisposable = w.Bare.Make()
	any.Dispose()
	check("Dispose of an entity without a hook", 0)
	any.Dispose()
	check("Dispose of an entity that is gone", 0)
	again = true
	w.Button.Make().Dispose()
	again = false
	check("Dispose in OnDispose", 0, "Button.Dispose", "View.Dispose")

	icon := w.Icon.Make()
	ecs.MakeRef[ui.View](icon.Id).Dispose()
	check("a ref to what the entity is not", 1)
	icon.Ref().Dispose()
	ui.Log = nil

	r = ecs.MakeRef[ui.View](w.Button.Make().Id)
	r.Store()
	check("Store", 1, "Button.Store", "View.Store", "Button.DisposeTransient")
	r.Restore()
	check("Restore", 1, "Button.ConstructTransient", "View.Restore", "Button.InitTransient")
	r.Store()
	ui.Log = nil
	r.Dispose()
	check("Dispose of a stored one", 0, "Button.DisposePersistent")

	// The commands of a task.
	r = ecs.MakeRef[ui.View](w.Button.Make().Id)
	ecs.TaskOf(id, func(views ecs.Commands[ui.View]) { views.Dispose(r) }).Run()
	check("Commands.Dispose", 0, "Button.Dispose", "View.Dispose")
	bare, own := w.Bare.Make().Ref(), ecs.MakeRef[ui.Bare](w.Icon.Make().Id)
	run := ecs.MakeWorldIn(id)
	run.Tasks(func(all ecs.Commands[ui.Bare]) {
		all.Free(bare)
		all.Free(own)
	})
	defer func() {
		err, _ := recover().(error)
		var p *ecs.TaskPanic
		if !errors.As(err, &p) || p.Value != "ecs: Commands.Free: game.Icon has the hook OnDispose, which Free does not call: use Commands.Dispose" {
			t.Errorf("Commands.Free of a base: %v", err)
		}
		check("Commands.Free of a base", 1)
	}()
	run.Update(1)
}
`,
	}, "./...")
}

// D141: with -tags ecscheck a task that writes a component it said it only
// reads panics, whatever it got the component through. An ordinary build does
// not look.
func TestTaskWrites(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import (
	"ecs"
	"sync/atomic"
)

type Pos struct{ X, Y int }

type Fuse struct{ Left int }

type Goal struct {
	Pos
	Speed int
}

type Uses struct {
	N    atomic.Int64
	Name string
}

type Bullet entity {
	Pos  *Pos
	Fuse *Fuse
}

type Runner entity { Goal *Goal }

type Door entity { Uses *Uses }

type Clock entity { Fuse *Fuse }

type PosQuery query { Pos *Pos ` + "`ecs:\"read\"`" + ` }

type GoalQuery query { Goal *Goal ` + "`ecs:\"read\"`" + ` }

type UsesQuery query { Uses *Uses ` + "`ecs:\"read\"`" + ` }

type MovedQuery query { Pos *Pos }

type W world {
	Bullet
	Runner
	Door
	Clock
}
`,
		"game/game_test.go": `package game

import (
	"errors"
	"strings"
	"testing"

	"ecs"
)

func TestWrites(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	id := w.EcsWorldId()
	w.Bullet.Make()
	bullet, runner, door := w.Bullet.Make().Ref(), w.Runner.Make().Ref(), w.Door.Make().Ref()
	block := w.Bullet.Make(4).Ref()
	clock := w.Clock.Make().Ref()
	type rows = ecs.Rows[PosQuery]
	type moved = ecs.Rows[MovedQuery]
	for _, c := range []struct {
		what string
		task ecs.Task
		want string
	}{
		{"nothing", ecs.TaskOf(id, func(r rows) { for q := range r.All() { _ = q.Pos.X }; _ = bullet.Get().Pos.X }), ""},
		{"through a Ref", ecs.TaskOf(id, func(rows) { bullet.Get().Pos.Y++ }), "writes game.Pos.Y of a game.Bullet"},
		{"in a loop", ecs.TaskOf(id, func(rows) { for b := range w.Bullet.Enum() { b.Pos.X++ } }), "writes game.Pos.X of a game.Bullet"},
		{"in a block", ecs.TaskOf(id, func(rows) { block.Get().Pos.X++ }), "writes game.Pos.X of a game.Bullet"},
		{"in a goroutine", ecs.TaskOf(id, func(rows) {
			done := make(chan bool)
			go func() { bullet.Get().Pos.X++; done <- true }()
			<-done
		}), "writes game.Pos.X of a game.Bullet"},
		{"for writing", ecs.TaskOf(id, func(moved) { bullet.Get().Pos.X++ }), ""},
		{"one that is read and written", ecs.TaskOf(id, func(rows, moved) { bullet.Get().Pos.X++ }), ""},
		{"not named", ecs.TaskOf(id, func(rows) { bullet.Get().Fuse.Left++ }), ""},
		{"a part", ecs.TaskOf(id, func(rows) { runner.Get().Goal.X++ }), "writes game.Goal.Pos.X of a game.Runner"},
		{"the rest of a part", ecs.TaskOf(id, func(rows) { runner.Get().Goal.Speed++ }), ""},
		{"the whole of a part", ecs.TaskOf(id, func(ecs.Rows[GoalQuery]) { runner.Get().Goal.X++ }), "writes game.Goal.Pos.X of a game.Runner"},
		{"a part for writing", ecs.TaskOf(id, func(ecs.Rows[GoalQuery], moved) { runner.Get().Goal.X++ }), ""},
		{"a part of what is written", ecs.TaskOf(id, func(rows, ecs.Write[Goal]) { runner.Get().Goal.X++ }), ""},
		{"the part elsewhere", ecs.TaskOf(id, func(rows, ecs.Write[Goal]) { bullet.Get().Pos.X++ }), "writes game.Pos.X of a game.Bullet"},
		{"the rest, next to it", ecs.TaskOf(id, func(ecs.Rows[GoalQuery], moved) { runner.Get().Goal.Speed++ }), "writes game.Goal.Speed of a game.Runner"},
		{"an atomic", ecs.TaskOf(id, func(ecs.Rows[UsesQuery]) { door.Get().Uses.N.Add(1) }), ""},
		{"next to an atomic", ecs.TaskOf(id, func(ecs.Rows[UsesQuery]) { door.Get().Uses.Name += "x" }), "writes game.Uses.Name of a game.Door"},
		{"Read", ecs.TaskOf(id, func(ecs.Read[Goal]) { runner.Get().Goal.Speed++ }), "writes game.Goal.Speed of a game.Runner"},
		{"Write", ecs.TaskOf(id, func(ecs.Write[Goal]) { runner.Get().Goal.Speed++ }), ""},
		{"ReadType of an entity", ecs.TaskOf(id, func(rows) { clock.Get().Fuse.Left++ }).ReadType(Clock_Type), "writes game.Fuse.Left of a game.Clock"},
		{"BlockType of an entity", ecs.TaskOf(id, func(rows) { clock.Get().Fuse.Left++ }).BlockType(Clock_Type), ""},
		{"WallRead", ecs.MakeTask(0, func() { clock.Get().Fuse.Left++ }).WallRead(EcsPackage.Id), "writes game.Fuse.Left of a game.Clock"},
		{"WallBlock", ecs.MakeTask(0, func() { clock.Get().Fuse.Left++ }).WallBlock(EcsPackage.Id), ""},
		{"alone", ecs.TaskOf(id, func(rows) { bullet.Get().Pos.X++ }).Alone(), ""},
		{"Commands", ecs.TaskOf(id, func(c ecs.Commands[Bullet]) { c.Make(func(b Bullet) { b.Pos.X = 7 }) }), ""},
		{"Each", ecs.TaskOf(id, ecs.Each(func(PosQuery) { bullet.Get().Pos.X++ })), "writes game.Pos.X of a game.Bullet"},
	} {
		run := ecs.MakeWorldIn(id)
		run.Tasks(c.task.Named("culprit"))
		var got string
		func() {
			defer func() {
				if err, _ := recover().(error); err != nil {
					var p *ecs.TaskPanic
					errors.As(err, &p)
					got = p.Value.(string)
				}
			}()
			run.Update(1)
		}()
		if !checked {
			c.want = ""
		}
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || got != "" && !strings.Contains(got, "culprit") {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}
`,
		"game/on_test.go":  "//go:build ecscheck\n\npackage game\n\nconst checked = true\n",
		"game/off_test.go": "//go:build !ecscheck\n\npackage game\n\nconst checked = false\n",
	}
	t.Run("on", func(t *testing.T) { testModule(t, files, "-tags", "ecscheck", "./...") })
	t.Run("off", func(t *testing.T) { testModule(t, files, "./...") })
}

// D142: Commands.Make of an entity that cannot be made one at a time is a
// compile error, of an entity of another package too. Freeing one is not.
func TestCommandsMake(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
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
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	write("land/land.gone", `package land

import (
	"ecs"
	"gamemath/vector2"
)

type Pos struct{ XY vector2.Int }

type Lock struct{ N int }

type Tile entity { Pos Pos }

func (Tile) fill_Pos(cell vector2.Int) Pos { return Pos{XY: cell} }

type Door entity {
	Tile
	Lock *Lock
}

type Shape entity { Lock *Lock `+"`ecs:\"abstract\"`"+` }

type Unit entity { Lock *Lock }

type W world {
	Tile
	Door
	Unit
}
`)
	write("game/game.go", `package game

import (
	"ecs"

	"example.com/m/land"
)

func Fine(units ecs.Commands[land.Unit], tiles ecs.Commands[land.Tile]) {
	units.Make(func(u land.Unit) { u.Lock.N = 1 })
	tiles.Free(ecs.Ref[land.Tile]{})
	tiles.Dispose(ecs.Ref[land.Tile]{})
}

func Generic[T ecs.Entity[T]](c ecs.Commands[T]) { c.Make(nil) }

type other struct{}

func (other) Make(func(land.Tile)) {}

func Other(o other) { o.Make(nil) }
`)
	build := func(pkg string) (string, error) {
		cmd := exec.Command(testGoCmd(), "build", pkg)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return filepath.ToSlash(string(out)), err
	}
	if out, err := build("./game"); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	write("land/make.gone", `package land

import "ecs"

func Dig(tiles ecs.Commands[Tile]) {
	tiles.Make(nil)
}
`)
	write("bad/bad.go", `package bad

import (
	"ecs"

	"example.com/m/land"
)

type own struct{ ecs.Commands[land.Tile] }

func Build(tiles ecs.Commands[land.Tile], doors ecs.Commands[land.Door], shapes *ecs.Commands[land.Shape], o own) {
	tiles.Make(func(land.Tile) {})
	f := doors.Make
	f(nil)
	shapes.Make(nil)
	o.Make(nil)
}
`)
	const tile = "ecs: Commands.Make: Tile is made only as a block, it computes Pos from its place there (D131); call the Make of TileStorage in a task that says BlockType(Tile_Type)"
	check := func(pkg string, want ...string) {
		t.Helper()
		out, err := build(pkg)
		if err == nil {
			t.Errorf("%s: built", pkg)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: no %q in:\n%s", pkg, w, out)
			}
		}
		if n := strings.Count(out, "ecs: Commands.Make"); n != len(want) {
			t.Errorf("%s: %d errors, want %d:\n%s", pkg, n, len(want), out)
		}
	}
	check("./land", "land/make.gone:6:7: "+tile)
	if err := os.Remove(filepath.Join(root, "land", "make.gone")); err != nil {
		t.Fatal(err)
	}
	check("./bad",
		"bad/bad.go:12:7: "+tile,
		"bad/bad.go:13:12: ecs: Commands.Make: Door is made only as a block",
		"bad/bad.go:15:8: ecs: Commands.Make: Shape is abstract, an abstract entity cannot be created (D35)",
		"bad/bad.go:16:3: "+tile,
	)
}

// D152: Free of an entity with the hook OnDispose, its own or of its base, is a
// compile error: of a storage and in a task, in another package too.
func TestFreeOfOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"land/land.gone": `package land

import "ecs"

type Lock struct{ N int }

type Door entity { Lock *Lock }

func (Door) OnDispose() {}

type Gate entity { Door }

type Wall entity { Lock *Lock }

type W world {
	Door
	Gate
	Wall
}

var _ ecs.Id
`,
		"fine/fine.go": `package fine

import (
	"ecs"

	"example.com/m/land"
)

func Fine(w *land.W, walls ecs.Commands[land.Wall], doors ecs.Commands[land.Door]) {
	w.Wall.Free(w.Wall.Make())
	w.Door.Make().Dispose()
	walls.Free(ecs.Ref[land.Wall]{})
	doors.Dispose(ecs.Ref[land.Door]{})
	new(DoorStorage).Free(land.Door{})
}

func Generic[T ecs.Entity[T]](c ecs.Commands[T], r ecs.Ref[T]) { c.Free(r) }

type DoorStorage struct{}

func (*DoorStorage) Free(land.Door) {}
`,
		"bad/bad.go": `package bad

import (
	"ecs"

	"example.com/m/land"
)

func Bad(w *land.W, doors ecs.Commands[land.Door], gates ecs.Commands[land.Gate]) {
	w.Door.Free(land.Door{})
	f := w.Gate.Free
	f(land.Gate{})
	doors.Free(ecs.Ref[land.Door]{})
	gates.Free(ecs.Ref[land.Gate]{})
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
	build := func(pkg string) (string, error) {
		cmd := exec.Command(testGoCmd(), "build", pkg)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return filepath.ToSlash(string(out)), err
	}
	if out, err := build("./fine"); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := build("./bad")
	if err == nil {
		t.Error("Free of an entity with OnDispose is built")
	}
	want := []string{
		"bad/bad.go:10:8: ecs: DoorStorage.Free: Door has the hook OnDispose, which Free does not call: use Dispose of the entity or of a ref to it (D152)",
		"bad/bad.go:11:13: ecs: GateStorage.Free: Gate has the hook OnDispose",
		"bad/bad.go:13:7: ecs: Commands.Free: Door has the hook OnDispose, which Free does not call: use Commands.Dispose (D152)",
		"bad/bad.go:14:7: ecs: Commands.Free: Gate has the hook OnDispose",
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in:\n%s", w, out)
		}
	}
	if n := strings.Count(out, "has the hook OnDispose"); n != len(want) {
		t.Errorf("%d errors, want %d:\n%s", n, len(want), out)
	}
}

// D70: a .gone file without a GONE declaration may not declare a name with the
// prefix of generated code either.
func TestReservedNameWithoutDeclarations(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"p.gone": "package m\n\nvar _gone_x int\n",
		"q.go":   "package m\n\nvar _gone_y int\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(testGoCmd(), "build", ".")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "p.gone:3:5: _gone_x: names starting with _gone_ are reserved") || strings.Contains(string(out), "_gone_y") {
		t.Errorf("build: %v\n%s", err, out)
	}
}

// An error in a GONE declaration comes without the type errors of the code
// generated from it, but with those of the source.
func TestNoErrorsOfGeneratedCode(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"m.gone": `package m

import "ecs"

type V struct{ N int }

type Other struct{ M int }

type B entity {
	View *V ` + "`ecs:\"virtual\"`" + `
}

type S entity {
	B
	View *Other
}

type W world {
	B
	S
}

var _ ecs.Id

var wrong int = "text"
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(testGoCmd(), "build", ".")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	var got []string
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, "m.gone:") {
			got = append(got, line)
		}
	}
	if err == nil || len(got) != 2 || !strings.Contains(got[0], "*Other does not embed *V") || !strings.Contains(got[1], `cannot use "text"`) {
		t.Errorf("build: %v\n%s", err, out)
	}
}

// D143: Explain tells a query that the query phase left out for an entity from
// one that finds nothing.
func TestExplainSkippedQueries(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"comp/comp.go": `package comp

type HP struct{ V int }

type Place struct{ X int }

type Left struct{ Place }

type Right struct{ Place }
`,
		// ant and bee do not import each other, and each has a query that finds
		// the entity of the other. Only the first one can import the second.
		"ant/ant.gone": `package ant

import (
	"ecs"

	"example.com/m/comp"
)

type Ant entity { HP *comp.HP }

type AntQuery query { HP *comp.HP }

type PlaceQuery query { Place *comp.Place }

func Heal(q AntQuery) { q.HP.V++ }
`,
		"bee/bee.gone": `package bee

import (
	"ecs"

	"example.com/m/comp"
)

type Bee entity { HP *comp.HP }

type BeeQuery query { HP *comp.HP }
`,
		"game/game.gone": `package game

import (
	"ecs"

	"example.com/m/ant"
	"example.com/m/bee"
	"example.com/m/comp"
)

type Twin entity {
	Left  *comp.Left
	Right *comp.Right
}

type Mark struct{ N int }

type Cell entity {
	Mark Mark
	Pair *Pair
}

func (Cell) fill_Mark(i int) Mark { return Mark{N: i} }

type Pair struct{ N int }

type W world {
	ant.Ant
	bee.Bee
	Twin
	Cell
}

type MarkQuery query { Mark *Mark }
`,
		"game/game_test.go": `package game

import (
	"testing"

	"ecs"
	"example.com/m/ant"
	"example.com/m/bee"
)

func ants(ecs.Rows[ant.AntQuery])    {}
func bees(ecs.Rows[bee.BeeQuery])    {}
func places(ecs.Rows[ant.PlaceQuery])    {}
func marks(ecs.Rows[MarkQuery])      {}

func TestExplain(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(ants, bees, places, marks, ecs.Each(ant.Heal))
	run.Update(1)
	want := ` + "`" + `game.ants    (ant.AntQuery finds bee.Bee, but the query phase left the rows out) starts at once
game.bees    <- game.ants (comp.HP)
game.places  (ant.PlaceQuery finds game.Twin, but the query phase left the rows out) starts at once
game.marks   (no entity has what game.MarkQuery asks for) starts at once
ant.Heal     (ant.AntQuery finds bee.Bee, but the query phase left the rows out) <- game.bees (comp.HP)
` + "`" + `
	if got := run.Explain(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
`,
	}, "./game")
}

// D145: SetMakeTrace hears of what the generated code makes, once each, and of
// nothing that Load reads or a RefPool gives back: that has the id it had.
func TestMakeTrace(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"p/p.gone": `package p

import "ecs"

type Pos struct {
	X int ` + "`ecs:\"dto\"`" + `
}

type Unit entity {
	Pos *Pos ` + "`ecs:\"save\"`" + `
}

type W world { Unit }
`,
		"p/p_test.go": `package p

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"
)

func Test(t *testing.T) {
	type made struct {
		id ecs.Id
		n  int
	}
	var got []made
	ecs.SetMakeTrace(func(first ecs.Id, n int) { got = append(got, made{first, n}) })
	defer ecs.SetMakeTrace(nil)
	expect := func(what string, want ...made) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: reported %v, want %v", what, got, want)
		}
		got = nil
	}

	w := NewW()
	defer func() { w.Destroy() }()
	expect("NewW")
	one := w.Unit.Make()
	expect("Make", made{one.Id, 1})
	block := w.Unit.Make(3)
	expect("Make(3)", made{block.Id, 3})

	var byTask ecs.Id
	run := ecs.MakeWorldIn(w.EcsWorldId())
	run.Tasks(ecs.TaskOf(w.EcsWorldId(), func(c ecs.Commands[Unit]) {
		c.Make(func(u Unit) { byTask = u.Id })
	}))
	run.Update(1)
	expect("Commands.Make", made{byTask, 1})

	pool := ecs.MakeRefPool().Store(one.Id, block.Id)
	for _, want := range []ecs.Id{one.Id, block.Id} {
		if r, ok := ecs.GetFromPoolOf[Unit](&pool, Unit_Type.Id); !ok || r.Id != want || !r.IsValid() {
			t.Fatalf("from the pool: %v, %v", r, ok)
		}
	}
	expect("RefPool")

	var buf bytes.Buffer
	defer ecs.BetweenFrames()()
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatal(err)
	}
	n := w.Unit.Len()
	w.Destroy()
	w = NewW()
	if err := w.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatal(err)
	}
	if n == 0 || w.Unit.Len() != n {
		t.Fatalf("%d entities after Load, want %d", w.Unit.Len(), n)
	}
	expect("Load")
	next := w.Unit.Make()
	expect("Make after Load", made{next.Id, 1})
}
`,
	}, "./p")
}

// D146: Destroy takes away the storages that the world does not declare too.
func TestDestroyUndeclaredStorages(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"p/p.gone": `package p

import "ecs"

type Pos struct{ X int }

type Unit entity { Pos *Pos }

type Extra entity { Pos *Pos }

type W world { Unit }

type Other world { Unit }

type PosQuery query { Pos *Pos }

func count(w ecs.WorldT) (n int) {
	for range ecs.QuerySeq[PosQuery](w) {
		n++
	}
	return n
}
`,
		"p/p_test.go": `package p

import (
	"testing"

	"ecs"
)

func Test(t *testing.T) {
	ecs.RunQueryRegistrations()
	other := NewOther()
	defer other.Destroy()
	kept := ExtraStorageInOrCreate(other.EcsWorldId()).Make().Ref()

	w := NewW()
	id := w.EcsWorldId()
	w.Unit.Make()
	old := ExtraStorageInOrCreate(id)
	ref := old.Make().Ref()
	block := old.Make(3).Ref()
	if n := count(id); n != 5 {
		t.Fatalf("%d rows, want 5", n)
	}
	w.Destroy()
	if ref.IsValid() || block.IsValid() || old.EntitiesCount() != 0 {
		t.Errorf("after Destroy: ref %v, block %v, %d entities", ref.IsValid(), block.IsValid(), old.EntitiesCount())
	}
	if ExtraStorageIn(id) != nil {
		t.Error("the storage is still that of the world")
	}

	w = NewW()
	if n := count(id); n != 0 {
		t.Errorf("a new world has %d rows", n)
	}
	// Until there is a new storage, the table has the tombstone of the old one,
	// which is not nil and no storage of the entity.
	if s := ecs.StorageFor(id, Extra_Type.Id); s == nil {
		t.Error("StorageFor: no tombstone")
	} else if _, ok := s.(ExtraStorageI); ok {
		t.Errorf("StorageFor: %T is a storage", s)
	}
	if ExtraStorageIn(id) != nil {
		t.Error("the new world has a storage that nobody made")
	}
	if _, ok := ref.Load(); ok || ref.IsValid() {
		t.Error("the ref into the destroyed world has an entity")
	}
	// The new storage goes on with the ids of the old one, as that of a declared
	// entity does (D49): a ref into the old world stays stale.
	fresh := ExtraStorageInOrCreate(id)
	if fresh == old {
		t.Error("the old storage again")
	}
	if ecs.StorageFor(id, Extra_Type.Id) != any(fresh) || ExtraStorageIn(id) != fresh {
		t.Error("the new storage is not that of the world")
	}
	for range 4 {
		fresh.Make()
	}
	if ref.IsValid() || block.IsValid() {
		t.Error("a ref into the destroyed world finds an entity of the new one")
	}
	w.Destroy()
	w.Destroy() // nothing to do

	if !kept.IsValid() || count(other.EcsWorldId()) != 1 {
		t.Error("Destroy touched another world")
	}
}
`,
	}, "./p")
}
