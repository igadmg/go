// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Computed fields of entities (D131).
//
// A field of an entity declared by value has no column. Its storage computes
// it from the place of the entity in its block whenever it hands out the
// entity, with the method fill_<field> that the user declares:
//
//	type MapTile entity {
//		xy    Position
//		Model *TileModel
//	}
//
//	func (MapTile) fill_xy(cell vector2.Int) Position { return Position{XY: cell} }
//
// The parameter says how many sizes a block of the entity has. Such an entity
// is made only as a block, and its Make takes exactly them: Make(w, h).

import (
	"fmt"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const (
	fillPrefix = "fill_"
	// maxDims bounds the N of a cell [N]int: the loops spell the sizes out.
	maxDims = 16
)

// filler is the method that computes a field.
type filler struct {
	owner  string // the entity that declares the field and the method
	method string
	dims   int
	// How the cell is spelled: a vector type of the package pkg, an array,
	// or else an int, the position in the block.
	pkg   string
	array bool
}

// vectorCells are the types of a cell with named coordinates.
var vectorCells = map[string][]string{
	"gamemath/vector2.Int": {"X", "Y"},
	"gamemath/vector3.Int": {"X", "Y", "Z"},
}

// value returns the expression of the field for the cell whose coordinates are
// the variables name0, name1, ..., in file.
func (c *filler) value(file *syntax.File, name string) string {
	arg := name + "0"
	switch {
	case c.array:
		var vars []string
		for i := range c.dims {
			vars = append(vars, name+strconv.Itoa(i))
		}
		arg = fmt.Sprintf("[%d]int{%s}", c.dims, strings.Join(vars, ", "))
	case c.pkg != "":
		var parts []string
		for i, field := range vectorCells[c.pkg+".Int"] {
			parts = append(parts, field+": "+name+strconv.Itoa(i))
		}
		arg = importQualifier(nil, file, c.pkg) + ".Int{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprintf("%s{}.%s(%s)", c.owner, c.method, arg)
}

// findFiller returns the method that computes the field f of the entity em,
// or nil if there is no good one, which it reports.
func findFiller(files []*syntax.File, em *entityMeta, f *entityField, comps *components, sink gone.Sink) *filler {
	name := fillPrefix + f.name
	want := fmt.Sprintf("func (%s) %s(cell vector2.Int) %s", em.name, name, f.expr)
	for _, bad := range []struct {
		flag uint32
		tag  string
		why  string
	}{
		{flagSave, "save", "it is not stored"},
		{flagVirtual, "virtual", "it cannot be overridden"},
		{flagAbstract, "abstract", "it cannot be overridden"},
	} {
		if f.flags&bad.flag != 0 {
			sink.Errorf(f.pos, "ecs: entity %s field %s: ecs:%q does not apply to a field by value: it is computed, %s (D131); a component of its own is a pointer: *%s", em.name, f.name, bad.tag, bad.why, f.expr)
			return nil
		}
	}
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, d := range file.DeclList {
			fn, ok := d.(*syntax.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Value != name {
				continue
			}
			recv := unparen(fn.Recv.Type)
			op, pointer := recv.(*syntax.Operation)
			if pointer {
				recv = op.X
			}
			if n, ok := recv.(*syntax.Name); !ok || n.Value != em.name {
				continue
			}
			if pointer || fn.Recv.Name != nil && fn.Recv.Name.Value != "_" {
				// The entity is only being put together.
				sink.Errorf(fn.Pos(), "ecs: %s.%s is called before there is an entity: write the receiver as (%s), without a name (D131)", em.name, name, em.name)
				return nil
			}
			c := &filler{owner: em.name, method: name}
			if len(fn.Type.ParamList) != 1 || !c.setCell(fn.Type.ParamList[0].Type, file) {
				sink.Errorf(fn.Pos(), "ecs: %s.%s takes the place of the entity in its block: one int, vector2.Int, vector3.Int or [N]int with N up to %d (D131)", em.name, name, maxDims)
				return nil
			}
			if len(fn.Type.ResultList) != 1 || comps.key(fn.Type.ResultList[0].Type, file) != f.key {
				sink.Errorf(fn.Pos(), "ecs: %s.%s computes the field %s: its result is %s (D131)", em.name, name, f.name, f.expr)
				return nil
			}
			return c
		}
	}
	sink.Errorf(f.pos, "ecs: entity %s field %s must be a pointer component, *%s, or have a method that computes it from the place in the block: %s (D131)", em.name, f.name, f.expr, want)
	return nil
}

// setCell sets what the cell is from the type of the parameter, declared in
// file, and reports whether it can be one.
func (c *filler) setCell(t syntax.Expr, file *syntax.File) bool {
	isInt := func(t syntax.Expr) bool {
		n, ok := unparen(t).(*syntax.Name)
		return ok && n.Value == "int"
	}
	switch t := unparen(t).(type) {
	case *syntax.Name:
		c.dims = 1
		return isInt(t)
	case *syntax.SelectorExpr:
		key := selectorKey(t, file)
		c.dims = len(vectorCells[key])
		c.pkg = strings.TrimSuffix(key, ".Int")
		return c.dims > 0
	case *syntax.ArrayType:
		n, ok := t.Len.(*syntax.BasicLit)
		if !ok || !isInt(t.Elem) {
			return false
		}
		dims, err := strconv.Atoi(n.Value)
		c.dims, c.array = dims, true
		return err == nil && 1 <= dims && dims <= maxDims
	}
	return false
}

// setDims sets em.dims, the number of the sizes of a block of em, from its
// computed fields, inherited ones included.
func setDims(em *entityMeta, sink gone.Sink) {
	var first *entityField
	for i := range em.fields {
		f := &em.fields[i]
		switch {
		case f.fill == nil:
		case first == nil:
			first, em.dims = f, f.fill.dims
		case f.fill.dims != em.dims:
			sink.Errorf(em.pos(), "ecs: entity %s: the cell of %s has %d dimensions and the one of %s has %d; a block has one shape (D131)", em.name, first.name, em.dims, f.name, f.fill.dims)
			return
		}
	}
}

// vars returns the names prefix0, prefix1, ... of n variables.
func vars(prefix string, n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = prefix + strconv.Itoa(i)
	}
	return strings.Join(names, ", ")
}

// makeParams are the parameters of Make of an entity with cells.
func makeParams(dims int) string {
	if dims <= 3 {
		return []string{"n", "w, h", "w, h, d"}[dims-1]
	}
	return vars("n", dims)
}

// renderCells writes the methods of the storage of em that find the cell of an
// entity: cellAt that of the entity id, with its Loc, and cellOf that of the
// member i of a block of a shape, with the sizes that the loop of Enum counts
// to (renderNextCell). They are methods of their own to keep the loop small
// enough for the inliner.
func renderCells(b *strings.Builder, em *entityMeta, alias string) {
	if em.dims == 0 {
		return
	}
	storage := gone.StorageTypeName(em.name)
	xs := vars("x", em.dims)
	fmt.Fprintf(b, "func (s *%s) cellAt(id %s.Id) (loc %s.Loc, %s int) {\n", storage, alias, alias, xs)
	if em.dims == 1 {
		b.WriteString("\tloc, _ = s.BlockLoc(id, 1)\n\treturn loc, loc.Index\n}\n\n")
		return
	}
	fmt.Fprintf(b, "\tloc, shape := s.BlockLoc(id, %d)\n", em.dims)
	fmt.Fprintf(b, "\t%s%s = s.cellOf(loc.Index, shape)\n\treturn\n}\n\n", xs, strings.Repeat(", _", em.dims-1))

	fmt.Fprintf(b, "func (s *%s) cellOf(i int, shape []int) (%s, %s int) {\n", storage, xs, vars("w", em.dims-1))
	for i := range em.dims - 1 {
		fmt.Fprintf(b, "\tw%d = shape[%d]\n\tx%d, i = i%%w%d, i/w%d\n", i, i, i, i, i)
	}
	fmt.Fprintf(b, "\tx%d = i\n\treturn\n}\n\n", em.dims-1)
}

// renderFirstCell writes what the loop of Enum starts a run r with: the
// variables x of the cell of its first entity.
func renderFirstCell(b *strings.Builder, em *entityMeta) {
	switch em.dims {
	case 0:
	case 1:
		b.WriteString("\t\t\tr.Shape(1)\n\t\t\tx0 := r.Loc().Index\n")
	default:
		fmt.Fprintf(b, "\t\t\t%s, %s := s.cellOf(r.Loc().Index, r.Shape(%d))\n", vars("x", em.dims), vars("w", em.dims-1), em.dims)
	}
}

// renderNextCell writes the start of the body of that loop: the variables y of
// the cell of this entity, and the step of x to the next one.
func renderNextCell(b *strings.Builder, em *entityMeta) {
	if em.dims == 0 {
		return
	}
	fmt.Fprintf(b, "\t\t\t\t%s := %s\n", vars("y", em.dims), vars("x", em.dims))
	b.WriteString("\t\t\t\tx0++\n")
	for i := range em.dims - 1 {
		fmt.Fprintf(b, "\t\t\t\tif x%d == w%d {\n\t\t\t\tx%d = 0\n\t\t\t\tx%d++\n", i, i, i, i+1)
	}
	b.WriteString("\t\t\t\t" + strings.Repeat("}\n", em.dims-1) + "\n")
}
