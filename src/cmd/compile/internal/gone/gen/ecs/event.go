// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Events. An event type is a struct whose own ecs.MetaTag says
// ecs:"event". A world lists it as it lists an entity; lowering gives the
// world the field <E> <E>Storage, and this generator declares
//
//	type <E>Storage = ecs.Events[<E>]
//
// in the event's package, so an imported event is lowered like an imported
// entity: the world's package does not need to know which it is. The
// world's generated code does need to: a queue has no world id and is not
// saved, so New, Destroy, EcsStorages, EcsSave and EcsLoad skip it,
// and Destroy resets it. An imported event is recognized by its MetaTag in
// the export data of its package.

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// ecsKind returns the kind an ecs tag (`ecs:"event"`, `ecs:"component:
// {transient}"`) starts with.
func ecsKind(tag string) string {
	v := reflect.StructTag(tag).Get("ecs")
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, ",:{ \t"); i >= 0 {
		v = v[:i]
	}
	return v
}

// isEventDecl reports a struct declaration whose embedded MetaTag says
// ecs:"event".
func isEventDecl(td *syntax.TypeDecl) bool {
	if td == nil || td.Name == nil {
		return false
	}
	st, ok := td.Type.(*syntax.StructType)
	if !ok {
		return false
	}
	for i, f := range st.FieldList {
		if f == nil || f.Name != nil || i >= len(st.TagList) || st.TagList[i] == nil {
			continue
		}
		if sel, ok := f.Type.(*syntax.SelectorExpr); !ok || sel.Sel == nil || sel.Sel.Value != "MetaTag" {
			continue
		}
		raw, err := strconv.Unquote(st.TagList[i].Value)
		if err == nil && ecsKind(raw) == "event" {
			return true
		}
	}
	return false
}

// hasEventDecl is the cheap check of Applicable: an event type among the
// top-level declarations of a .gone file. A .go file is plain Go: a struct
// tagged as an event there is an ordinary struct (D50, O10).
func hasEventDecl(files []*syntax.File) bool {
	for _, f := range files {
		if f == nil || !gone.IsGoneSource(f) {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && isEventDecl(td) {
				return true
			}
		}
	}
	return false
}

// isEvent reports that the imported type key ("path.Name") is an event.
func (t *importedTypes) isEvent(key string) bool {
	if t == nil || t.imports == nil {
		return false
	}
	path, name, ok := splitKey(key)
	if !ok {
		return false
	}
	st, ok := t.imports.Struct(path, name)
	if !ok {
		return false
	}
	for _, f := range st.Fields {
		if f.Embedded && f.TypeName == "MetaTag" && ecsKind(f.Tag) == "event" {
			return true
		}
	}
	return false
}

// generateEvents declares <E>Storage for the package's event types.
func generateEvents(structDecl map[string]*syntax.TypeDecl, structFile map[string]*syntax.File, events map[string]bool, sink gone.Sink) ([]gone.Output, error) {
	names := make([]string, 0, len(events))
	for name := range events {
		names = append(names, name)
	}
	slices.Sort(names)
	var outputs []gone.Output
	for _, name := range names {
		td, file := structDecl[name], structFile[name]
		alias, ok := gone.CodeAlias(file, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(td.Pos(), "ecs: event %s: add import %q", name, runtimePath)
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "package %s\n\n", file.PkgName.Value)
		gone.Line(&b, td.Pos())
		fmt.Fprintf(&b, "// %s is the queue of %s events a world holds.\n", gone.StorageTypeName(name), name)
		fmt.Fprintf(&b, "type %s = %s.Events[%s]\n", gone.StorageTypeName(name), alias, name)
		decls, err := gone.ParseGenerated(b.String())
		if err != nil {
			return nil, fmt.Errorf("ecs: generated event %s: %w", name, err)
		}
		outputs = append(outputs, gone.Output{File: file, Decls: decls})
	}
	return outputs, nil
}
