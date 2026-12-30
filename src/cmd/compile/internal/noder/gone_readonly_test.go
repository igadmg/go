// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
)

const readEcs = `package ecs

type Query struct{ Id int }

type MetaTag struct{}

type Archetype struct{ Id int }

type Ref struct{ Id int }

func (r Ref) Get() int { return r.Id }
func (r *Ref) Store()  { r.Id = 1 }
`

// Lines that must be reported end in a comment with a part of the message.
// The same check of gonepls has its test on readEcs and readSource
// (tools/gopls/internal/analysis/gonecheck).
const readSource = `package p

import "ecs"

type Inner struct{ N int }

func (i *Inner) Set()    {}
func (i Inner) Get() int { return i.N }

type Vel struct {
	Inner
	*Other
	DX     int
	Arr    [3]int
	List   []Inner
	Map    map[string]int
	Owner  *Other
	Target ecs.Ref
	Fn     func()
}

type Other struct{ M int }

func (o *Other) Touch() {}

func (v *Vel) Scale()   {}
func (v Vel) Len() int  { return v.DX }

type Q struct {
	ecs.Query
	Pos *Vel
	Vel *Vel ` + "`ecs:\"read\"`" + `
}

type Plain struct {
	Vel *Vel ` + "`ecs:\"read\"`" + `
}

type Row struct{ Q }

type ByValue struct {
	ecs.Query
	Pos *Vel
	Vel Vel
}

type ValueRow struct{ ByValue }

type PlainValue struct{ Vel Vel }

type Tile struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
	Vel Vel
	Pos *Vel
}

type Heir struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	Tile
	HP *Other
}

type World struct {
	ecs.MetaTag ` + "`ecs:\"world\"`" + `
	Vel Vel
}

func readsEntity(e Tile, h Heir, w *World) Vel {
	e.Pos.DX = e.Vel.DX + e.Vel.Len()
	*e.Pos = h.Vel
	e.Pos = nil
	e.Id = 1
	h.HP.M = h.Pos.DX
	v := h.Vel
	v.DX = 1
	w.Vel.DX = 1
	return e.Vel
}

func writesEntity(e Tile, h *Heir) {
	e.Vel.DX = 1 // cannot assign through e.Vel: entity Tile computes Vel whenever it is read
	e.Vel = Vel{} // cannot assign
	use(&e.Vel) // cannot take an address
	e.Vel.Scale() // cannot call method Scale, which has a pointer receiver, on e.Vel
	h.Vel.DX++ // cannot assign through h.Vel: entity Tile computes
	h.Tile.Vel.DX = 1 // cannot assign
}

func use(...any)    {}
func take(v *Vel)   {}

func reads(q Q, r *Row, p Plain) *Vel {
	q.Pos.DX = q.Vel.DX
	q.Pos.Scale()
	take(q.Pos)
	*q.Pos = *q.Vel
	v := *q.Vel
	v.DX = 1
	if q.Vel != nil && nil == (q.Vel) && q.Vel == q.Pos {
		use(q.Vel.DX, q.Vel.Arr[0], q.Vel.List, q.Vel.List[0].N, len(q.Vel.List), q.Vel.Owner)
	}
	for i, x := range q.Vel.List {
		use(i, x)
	}
	_ = q.Vel.Len() + q.Vel.Get() + q.Vel.Inner.Get() + q.Vel.Target.Get()
	q.Vel.Touch()
	q.Vel.Owner.Touch()
	q.Vel.Fn()
	q.Pos.List = append(q.Vel.List, Inner{})
	copy(q.Pos.List, q.Vel.List)
	_ = q.Vel.List[1:]
	p.Vel.DX = 1
	take(p.Vel)
	q = Q{Vel: q.Pos}
	_ = r.Vel.DX
	q.Pos.Arr[q.Vel.DX] = 1
	return q.Pos
}

func give(v Vel) {}

func readsValue(q ByValue, r *ValueRow, p PlainValue) Vel {
	q.Pos.DX = q.Vel.DX
	*q.Pos = q.Vel
	give(q.Vel)
	v := q.Vel
	v.DX = 1
	v.Scale()
	_ = &v
	use(q.Vel.Arr[0], q.Vel.List[1:], len(q.Vel.List), q.Vel.Len(), q.Vel.Get(), q.Vel.Target.Get())
	for i, x := range q.Vel.List {
		use(i, x)
	}
	q.Vel.Touch()
	q.Vel.Fn()
	q.Id = 1
	q.Query = ecs.Query{}
	q.Pos = nil
	q = ByValue{Vel: r.Vel}
	p.Vel.DX = 1
	p.Vel.Scale()
	return q.Vel
}

func writesValue(q ByValue, r *ValueRow) {
	q.Vel.DX = 1 // cannot assign through q.Vel: query ByValue has a copy of Vel; to write
	q.Vel.DX++ // cannot assign
	q.Vel = Vel{} // cannot assign
	q.Vel.Arr[1] = 1 // cannot assign
	q.Vel.List[0].N = 1 // cannot assign
	q.Vel.Map["a"] = 1 // cannot assign
	q.Vel.Owner.M = 1 // cannot assign
	r.Vel.DX = 1 // cannot assign through r.Vel
	use(&q.Vel) // cannot take an address
	use(&q.Vel.DX) // cannot take an address
	use(q.Vel.Arr[:]) // cannot take an address
	q.Vel.Scale() // cannot call method Scale, which has a pointer receiver, on q.Vel
	q.Vel.Set() // cannot call method Set
	q.Vel.Target.Store() // cannot call method Store
	copy(q.Vel.List, q.Pos.List) // cannot copy
	clear(q.Vel.Map) // cannot clear
}

func writes(q Q, r *Row) *Vel {
	q.Vel.DX = 1 // cannot assign through q.Vel: query Q only reads Vel
	q.Vel.DX++ // cannot assign
	q.Vel.DX += 2 // cannot assign
	(*q.Vel).DX = 1 // cannot assign
	*q.Vel = Vel{} // cannot assign
	q.Vel = nil // cannot assign
	q.Vel.Arr[1] = 1 // cannot assign
	q.Vel.List[0].N = 1 // cannot assign
	q.Vel.Map["a"] = 1 // cannot assign
	q.Vel.Owner.M = 1 // cannot assign
	q.Pos.DX, q.Vel.DX = 1, 2 // cannot assign
	for q.Vel.DX = range 3 { // cannot assign
	}
	r.Vel.DX = 1 // cannot assign through r.Vel: query Q only reads Vel
	r.Q.Vel.DX = 1 // cannot assign
	use(&q.Vel.DX) // cannot take an address
	use(&q.Vel) // cannot take an address
	use(q.Vel.Arr[:]) // cannot take an address
	q.Vel.Scale() // cannot call method Scale, which has a pointer receiver, on q.Vel
	q.Vel.Set() // cannot call method Set
	q.Vel.List[0].Set() // cannot call method Set
	q.Vel.Target.Store() // cannot call method Store
	f := q.Vel.Scale // cannot call method Scale
	f()
	take(q.Vel) // cannot use as a value the pointer
	v := q.Vel // cannot use as a value
	_ = Q{Pos: q.Vel} // cannot use as a value
	func() { q.Vel.DX = 1 }() // cannot assign
	copy(q.Vel.List, q.Pos.List) // cannot copy
	clear(q.Vel.Map) // cannot clear
	delete(q.Vel.Map, "") // cannot delete
	_ = v
	return q.Vel // cannot use as a value
}

// An accessor is on the line of the field it reads, as the generator puts it,
// and has its name of the receiver: gonepls, which runs these cases too, goes by
// that.
type Bag struct {
	List []*Other ` + "`ecs:\"a\"`" + `; Tab map[string]int ` + "`ecs:\"a: Table\"`" + `; sub *Other ` + "`ecs:\"a\"`" + `; Own []int ` + "`ecs:\"a\"`" + `; Off []int ` + "`ecs:\"a_\"`" + ` }; func (_gone_ecs_q BagQ) List() []*Other { return _gone_ecs_q.Bag.List }; func (_gone_ecs_q BagQ) GetList(i int) *Other { return _gone_ecs_q.Bag.List[i] }; func (_gone_ecs_q BagQ) Table() map[string]int { return _gone_ecs_q.Bag.Tab }; func (_gone_ecs_q BagQ) Sub() *Other { return _gone_ecs_q.Bag.sub }; func (_gone_ecs_e BagTile) List() []*Other { return _gone_ecs_e.Bag.List }; func (_gone_ecs_q BagRW) List() []*Other { return _gone_ecs_q.Bag.List }; func (_gone_ecs_q BagOff) List() []*Other { return _gone_ecs_q.Two.List }; func (_gone_ecs_q BagQ) Off() []int { return nil }

type Two struct{ Bag }

type BagQ struct {
	ecs.Query
	Bag *Bag ` + "`ecs:\"read\"`" + `
}

func (q BagQ) Own() []int { return append([]int(nil), q.Bag.Own...) }

type BagTile struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
	Bag Bag
}

type BagHeir struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	BagTile
}

type BagRow struct{ BagQ }

type BagRW struct {
	ecs.Query
	Bag *Bag
}

// List is the one of Two.
type BagOff struct {
	ecs.Query
	Bag *Bag ` + "`ecs:\"read, a_\"`" + `
	Two *Two
}

func readsBag(q BagQ, w BagRW, o BagOff, e BagTile) []*Other {
	w.List()[0].M = q.List()[0].M + len(q.List()) + q.Table()["a"]
	w.List()[0] = q.GetList(0)
	o.List()[0] = nil
	q.Own()[0] = 1
	q.Off()[0] = 1
	l := q.List()
	l[0] = nil
	f := q.List
	f()[0] = nil
	for _, o := range q.List() {
		o.Touch()
	}
	q.Sub().Touch()
	copy(w.List(), q.List())
	return e.List()
}

func writesBag(q BagQ, r BagRow, e BagTile, h *BagHeir) {
	q.List()[0] = nil // cannot assign through q.List(): query BagQ only reads Bag
	q.List()[0].M = 1 // cannot assign
	q.GetList(0).M++ // cannot assign through q.GetList(0): query BagQ
	(q.List)()[0] = nil // cannot assign
	(q.List())[0] = nil // cannot assign
	q.Table()["a"] = 1 // cannot assign through q.Table()
	q.Sub().M = 1 // cannot assign through q.Sub()
	use(&q.List()[0]) // cannot take an address
	copy(q.List(), q.Bag.List) // cannot copy
	clear(q.Table()) // cannot clear
	r.List()[0] = nil // cannot assign through r.List(): query BagQ only reads Bag
	e.List()[0] = nil // cannot assign through e.List(): entity BagTile computes Bag
	h.List()[0] = nil // cannot assign through h.List(): entity BagTile computes Bag
}

func generated(_gone_ecs_q Q) []any {
	return []any{_gone_ecs_q.Vel}
}

func generic[T any](q Q, t T) T {
	q.Vel.DX = 1 // cannot assign
	return t
}
`

type readImporter struct{ ecs *types2.Package }

func (i readImporter) Import(string) (*types2.Package, error) { return i.ecs, nil }

type readErrors map[uint][]string

func (e readErrors) Errorf(pos syntax.Pos, format string, args ...any) {
	e[pos.Line()] = append(e[pos.Line()], fmt.Sprintf(format, args...))
}

func TestCheckReadFields(t *testing.T) {
	check := func(path, src string, imp types2.Importer) (*types2.Package, *syntax.File, *types2.Info) {
		f, err := syntax.Parse(syntax.NewFileBase(path+".go"), strings.NewReader(src), nil, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types2.Info{
			StoreTypesInSyntax: true,
			Uses:               make(map[*syntax.Name]types2.Object),
			Selections:         make(map[*syntax.SelectorExpr]*types2.Selection),
		}
		conf := types2.Config{Importer: imp}
		pkg, err := conf.Check(path, []*syntax.File{f}, info)
		if err != nil {
			t.Fatal(err)
		}
		return pkg, f, info
	}
	ecs, _, _ := check("ecs", readEcs, nil)
	_, file, info := check("p", readSource, readImporter{ecs})

	var generated []syntax.Decl
	for _, d := range file.DeclList {
		if fd, ok := d.(*syntax.FuncDecl); ok && fd.Name.Value == "generated" {
			generated = append(generated, d)
		}
	}
	got := make(readErrors)
	checkReadFields([]*syntax.File{file}, info, generated, got)

	want := regexp.MustCompile(`// (cannot .*)$`)
	for i, line := range strings.Split(readSource, "\n") {
		errs := got[uint(i+1)]
		m := want.FindStringSubmatch(line)
		switch {
		case m == nil && len(errs) > 0:
			t.Errorf("line %d: %s\nunexpected: %q", i+1, line, errs)
		case m != nil && (len(errs) != 1 || !strings.Contains(errs[0], m[1])):
			t.Errorf("line %d: %s\ngot %q", i+1, line, errs)
		}
	}
}
