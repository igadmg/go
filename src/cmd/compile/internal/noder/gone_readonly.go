// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
)

// A query field tagged ecs:"read" (D114) gives a component that the code may
// read and not change: the barriers of a task are made of the queries it
// runs, so a write through such a field would be a data race.
//
// The field is a pointer to the component, or a copy of it if it is declared
// by value (D130): a write to the copy would be lost, and one through a slice
// or a pointer in it would be a race again. The check follows every use q.F of
// the field outwards, q.F.X[i].Y, while it stays inside the component, and
// reports
//
//   - an assignment to it, an address taken of it, a method with a pointer
//     receiver called on it;
//   - the pointer q.F itself used for anything but reading through it: whoever
//     gets the pointer can write. A copy may go anywhere.
//
// A field of an entity declared by value is a copy too: its storage computes it
// whenever it hands out the entity (D131). A write to it would be lost, so it
// is checked in the same way.
//
// A slice, a map or a pointer read out of the component is a value like any
// other in Go, and what is done with a copy of it is not followed.

const callsMethod = "cannot call method "

// readUse is what a field that is only read was found to be.
type readUse struct {
	query  string // the name of the query or entity type
	field  string
	value  bool // a copy of the component, not a pointer tagged ecs:"read"
	entity bool // a computed field of an entity
}

// why says what makes the field read-only.
func (u readUse) why() string {
	if u.entity {
		return "entity " + u.query + " computes " + u.field + " whenever it is read, nothing stores a change (D131)"
	}
	if u.value {
		return "query " + u.query + " has a copy of " + u.field + "; to write the component, declare the field as a pointer (D130)"
	}
	return "query " + u.query + " only reads " + u.field + " (ecs:\"read\", D114)"
}

// checkReadFields reports the writes through the read-only fields of queries and
// entities in files.
// Generated code is left out: EcsFields hands out the pointers on purpose.
func checkReadFields(files []*syntax.File, info *types2.Info, generated []syntax.Decl, sink gone.Sink) {
	// Nearly every package has none, and finding that out takes no walk.
	uses := make(map[*syntax.SelectorExpr]readUse)
	kinds := make(map[*types2.Struct]rowKind)
	for x, sel := range info.Selections {
		if u, ok := readField(sel, kinds); ok {
			uses[x] = u
		}
	}
	if len(uses) == 0 {
		return
	}
	skip := make(map[syntax.Node]bool, len(generated))
	for _, d := range generated {
		skip[d] = true
	}
	for _, file := range files {
		var stack []syntax.Node
		syntax.Inspect(file, func(n syntax.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if skip[n] {
				return false
			}
			if x, ok := n.(*syntax.SelectorExpr); ok {
				if u, ok := uses[x]; ok {
					if what := readViolation(info, x, stack, u.value); what != "" {
						hint := ""
						if strings.HasPrefix(what, callsMethod) {
							hint = "; a method that changes nothing can have a value receiver"
						}
						sink.Errorf(x.Pos(), "%s %s: %s%s", what, syntax.String(x), u.why(), hint)
					}
				}
			}
			stack = append(stack, n)
			return true
		})
	}
}

// readField reports whether sel selects a field that a query or an entity holds
// by value, or that a query tags ecs:"read". It keeps in kinds what the structs
// are.
func readField(sel *types2.Selection, kinds map[*types2.Struct]rowKind) (readUse, bool) {
	if sel.Kind() != types2.FieldVal {
		return readUse{}, false
	}
	t := sel.Recv()
	index := sel.Index()
	for _, i := range index[:len(index)-1] {
		st := structUnder(t)
		if st == nil {
			return readUse{}, false
		}
		t = st.Field(i).Type()
	}
	st, last := structUnder(t), index[len(index)-1]
	if st == nil || st.Field(last).Embedded() { // ecs.Query itself
		return readUse{}, false
	}
	_, pointer := st.Field(last).Type().Underlying().(*types2.Pointer)
	if pointer && (st.Tag(last) == "" || !gone.ParseECSTag(st.Tag(last)).Has("read")) {
		return readUse{}, false
	}
	kind, seen := kinds[st]
	if !seen {
		kind = rowKindOf(st)
		kinds[st] = kind
	}
	if kind == noRow || kind == entityRow && (pointer || st.Field(last).Name() == "_") {
		return readUse{}, false
	}
	if p, ok := types2.Unalias(t).(*types2.Pointer); ok {
		t = p.Elem()
	}
	name := "?"
	if n, ok := types2.Unalias(t).(*types2.Named); ok {
		name = n.Obj().Name()
	}
	return readUse{query: name, field: st.Field(last).Name(), value: !pointer, entity: kind == entityRow}, true
}

// structUnder returns the struct that t, or what t points to, is.
func structUnder(t types2.Type) *types2.Struct {
	if p, ok := t.Underlying().(*types2.Pointer); ok {
		t = p.Elem()
	}
	st, _ := t.Underlying().(*types2.Struct)
	return st
}

// rowKind is what a struct with read-only fields can be.
type rowKind uint8

const (
	noRow rowKind = iota
	queryRow
	entityRow
)

// rowKindOf reports what st is: a query embeds ecs.Query, and an entity,
// derived ones included, an ecs.MetaTag that says so.
func rowKindOf(st *types2.Struct) rowKind {
	for i := range st.NumFields() {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		n, ok := types2.Unalias(f.Type()).(*types2.Named)
		if !ok {
			continue
		}
		o := n.Obj()
		if o.Pkg() == nil || o.Pkg().Path() != "ecs" {
			continue
		}
		switch o.Name() {
		case "Query":
			return queryRow
		case "MetaTag":
			if gone.ParseECSTag(st.Tag(i)).Kind() == "archetype" {
				return entityRow
			}
		}
	}
	return noRow
}

// readViolation returns what is done with the component that x, a read-only
// field, points to or, if value is set, is a copy of, or "" if it is only read.
// The parents of x are on stack, the nearest one last.
func readViolation(info *types2.Info, x *syntax.SelectorExpr, stack []syntax.Node, value bool) string {
	const (
		assigns = "cannot assign through"
		address = "cannot take an address inside"
		escapes = "cannot use as a value the pointer"
	)
	var cur syntax.Node = x
	inside := value // cur is the component or a part of it, not the pointer to it
	used := func() string {
		if inside {
			return ""
		}
		return escapes
	}
	for i := len(stack) - 1; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *syntax.ParenExpr:

		case *syntax.SelectorExpr:
			sel := info.Selections[p]
			if sel == nil {
				return used()
			}
			if sel.Kind() != types2.FieldVal {
				if changesReceiver(sel, inside) {
					return callsMethod + p.Sel.Value + ", which has a pointer receiver, on"
				}
				return ""
			}
			inside = true

		case *syntax.IndexExpr:
			if p.X != cur {
				return used()
			}
			inside = true

		case *syntax.SliceExpr:
			if p.X == cur && inside {
				if _, ok := typeOf(cur).Underlying().(*types2.Array); ok {
					return address
				}
			}
			return used()

		case *syntax.Operation:
			switch {
			case p.Y == nil && p.Op == syntax.And:
				return address
			case p.Y == nil && p.Op == syntax.Mul:
				inside = true
			case p.Op == syntax.Eql || p.Op == syntax.Neq:
				return ""
			default:
				return used()
			}

		case *syntax.ListExpr:
			// a, b = b, a: the statement tells the sides apart.

		case *syntax.AssignStmt:
			if p.Lhs == cur {
				return assigns
			}
			return used()

		case *syntax.RangeClause:
			if p.Lhs == cur {
				return assigns
			}
			return used()

		case *syntax.CallExpr:
			if name, ok := syntax.Unparen(p.Fun).(*syntax.Name); ok && len(p.ArgList) > 0 && p.ArgList[0] == cur {
				if _, ok := info.Uses[name].(*types2.Builtin); ok {
					switch name.Value {
					case "clear", "copy", "delete":
						return "cannot " + name.Value + " a part of"
					}
				}
			}
			return used()

		default:
			return used()
		}
		cur = stack[i]
	}
	return used()
}

// typeOf returns the type of the expression n.
func typeOf(n syntax.Node) types2.Type {
	return n.(syntax.Expr).GetTypeInfo().Type
}

// changesReceiver reports whether the method sel, called on a part of a
// component (inside) or through the pointer to one, gets a pointer into the
// component. A pointer that the component holds is a value it is read from.
func changesReceiver(sel *types2.Selection, inside bool) bool {
	sig, ok := sel.Obj().Type().(*types2.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	if _, ok := types2.Unalias(sig.Recv().Type()).(*types2.Pointer); !ok {
		return false
	}
	t := sel.Recv()
	index := sel.Index()
	if len(index) > 1 {
		inside = true
	}
	for _, i := range index[:len(index)-1] {
		st := structUnder(t)
		if st == nil {
			return true
		}
		t = st.Field(i).Type()
	}
	_, held := t.Underlying().(*types2.Pointer)
	return !(inside && held)
}
