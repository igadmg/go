// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ecscheck

package ecs

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"unsafe"
)

// A task that writes a component it said it only reads (D141) runs next to
// others that read it. The compiler finds such a write through a field of a
// query, but not through a Ref or a loop over a storage. So the task copies the
// columns that it may only read when it first uses a storage, and compares them
// when it ends. Nobody else writes them meanwhile: their barriers would be in
// conflict with those of the task.
//
// It is the memory of the components that is compared, not what they point to,
// and a write of the value that was there is not seen.

// pageCopy is a run of components of one column, and what was in it.
type pageCopy struct {
	storage *BaseStorage
	typ     reflect.Type
	spans   []span
	page    []byte
	old     []byte
}

// span is a range of the bytes of a component.
type span struct{ from, to uintptr }

// checkedColumn is a *ComponentStorage of any component.
type checkedColumn interface {
	eachPage(f func(typ reflect.Type, page []byte))
}

// eachPage calls f with the memory of the components of s.
func (s *ComponentStorage[T]) eachPage(f func(typ reflect.Type, page []byte)) {
	typ := reflect.TypeFor[T]()
	add := func(page []T) {
		if len(page) > 0 {
			f(typ, unsafe.Slice((*byte)(unsafe.Pointer(&page[0])), uintptr(len(page))*typ.Size()))
		}
	}
	if typ.Size() == 0 {
		return
	}
	for i := 0; i < s.Slots(); {
		page := s.Page(Loc{Index: i})
		if len(page) == 0 {
			break
		}
		add(page)
		i += len(page)
	}
	for _, page := range s.blocks {
		add(page)
	}
}

// copyRead copies what the task may only read of the components of s.
func (c *checkedTask) copyRead(s *BaseStorage) {
	v := StorageFor(s.world, s.typeId)
	if g, ok := v.(interface{ EcsBase() *BaseStorage }); !ok || g.EcsBase() != s {
		return // a storage made by hand
	}
	p := reflect.ValueOf(v)
	if p.Kind() != reflect.Pointer || p.Elem().Kind() != reflect.Struct {
		return
	}
	for _, f := range p.Elem().Fields() {
		column, ok := reflect.NewAt(f.Type(), f.Addr().UnsafePointer()).Interface().(checkedColumn)
		if !ok {
			continue
		}
		var spans []span
		column.eachPage(func(typ reflect.Type, page []byte) {
			if spans == nil {
				if spans = c.task.barriers.onlyRead(typ); spans == nil {
					spans = []span{}
				}
			}
			if len(spans) == 0 {
				return
			}
			old := make([]byte, len(page))
			for _, r := range pageSpans(spans, typ.Size(), len(page)) {
				copy(old[r.from:r.to], page[r.from:r.to])
			}
			c.copies = append(c.copies, pageCopy{s, typ, spans, page, old})
		})
	}
}

// pageSpans returns the spans of a page of n bytes with components of the given
// size: the page itself if the spans are the whole component.
func pageSpans(spans []span, size uintptr, n int) []span {
	if spans[0] == (span{0, size}) {
		return []span{{0, uintptr(n)}}
	}
	var out []span
	for at := uintptr(0); at < uintptr(n); at += size {
		for _, r := range spans {
			out = append(out, span{at + r.from, at + r.to})
		}
	}
	return out
}

// onlyRead returns the bytes of a component of type typ that a task with the
// barriers b reads and does not write. It may use a part of a component only,
// the one that a query names, and other tasks may write the rest then.
//
// What the packages sync and sync/atomic declare is left out: a task may lock
// or count in a component that it reads.
func (b barriers) onlyRead(typ reflect.Type) []span {
	var spans []span
	whole := true
	var walk func(t reflect.Type, at uintptr, component, read bool)
	walk = func(t reflect.Type, at uintptr, component, read bool) {
		switch t.PkgPath() {
		case "sync", "sync/atomic", "internal/sync":
			whole = false
			return
		}
		if component {
			reads, writes := b.uses(typeName(t))
			if writes {
				whole = false
				return
			}
			read = read || reads
		}
		if t.Kind() == reflect.Struct && t.NumField() > 0 {
			for f := range t.Fields() {
				part := f.Anonymous && f.Type.Kind() != reflect.Pointer && f.Type.Name() != ""
				walk(f.Type, at+f.Offset, part, read)
			}
			return
		}
		if !read {
			whole = false
			return
		}
		if t.Size() > 0 {
			spans = append(spans, span{at, at + t.Size()})
		}
	}
	walk(typ, 0, true, false)
	if whole {
		return []span{{0, typ.Size()}}
	}
	return spans
}

// uses reports whether b says that the task reads or writes the component of
// the full name name, itself or with its package.
func (b barriers) uses(name string) (reads, writes bool) {
	registerMu.Lock()
	t := componentByName[name]
	registerMu.Unlock()
	if t == nil {
		return false, false // no task names it
	}
	pkg := PackageOf(t.Id)
	_, read := b.read[t.Id]
	_, readWall := b.readWall[pkg]
	_, block := b.block[t.Id]
	_, blockWall := b.blockWall[pkg]
	return read || pkg != 0 && readWall, block || pkg != 0 && blockWall
}

// checkWrites panics if the task wrote what it may only read.
func (c *checkedTask) checkWrites() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.copies {
		for _, r := range pageSpans(p.spans, p.typ.Size(), len(p.page)) {
			if bytes.Equal(p.old[r.from:r.to], p.page[r.from:r.to]) {
				continue
			}
			at := r.from
			for p.old[at] == p.page[at] {
				at++
			}
			panic(fmt.Sprintf(`ecs: task %s writes %s of a %s, and says that it only reads it: take the component for writing, without ecs:"read" in the query or as an ecs.Write`,
				c.task.Name(), shortName(typeName(p.typ))+fieldAt(p.typ, at%p.typ.Size()), shortName(RegisteredTypeName(p.storage.typeId))))
		}
	}
}

// fieldAt returns the selector of the field of t that has the byte at.
func fieldAt(t reflect.Type, at uintptr) string {
	if t.Kind() != reflect.Struct {
		return ""
	}
	fields := slices.Collect(t.Fields())
	for _, f := range slices.Backward(fields) {
		if f.Offset <= at && at < f.Offset+f.Type.Size() {
			return "." + f.Name + fieldAt(f.Type, at-f.Offset)
		}
	}
	return ""
}
