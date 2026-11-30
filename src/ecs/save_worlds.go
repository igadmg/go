// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"log/slog"
	"reflect"
	"slices"
)

// SaveWorld is one saved world in the save header: its name and id in the
// process that wrote the save, and its storages in data order.
type SaveWorld struct {
	Name     string
	Id       WorldT
	Storages []SaveStorage
}

// SavableWorld is implemented by generated world types. Game code calls Save
// and Load; these methods are the per-world parts of them.
type SavableWorld interface {
	// EcsWorldId returns the registered id of the world.
	EcsWorldId() WorldT
	// EcsStorages describes the storages of the world in data order.
	EcsStorages() []SaveStorage
	// EcsSave writes the data of every storage, filtering ids with f.
	EcsSave(enc Encoder, f *SaveFilter) error
	// EcsLoad reads what EcsSave wrote, translating ids with remap.
	EcsLoad(dec Decoder, remap *IdRemap) error
}

// Save writes the given worlds into one save stream. Only these worlds are
// saved; every other world is temporary. A reference from saved data to an
// entity of a temporary world is written as InvalidId and reported with
// slog.Error, once per temporary world.
//
// Passing the same world twice or an unregistered world is an error.
func Save(enc Encoder, worlds ...SavableWorld) error {
	f := &SaveFilter{saved: map[WorldT]bool{}}
	header := SaveHeader{
		Format: SaveFormat,
		Schema: CurrentSchema().Header(),
		Types:  SavedTypeIds(),
	}
	for _, w := range worlds {
		id := w.EcsWorldId()
		name, ok := WorldName(id)
		if !ok {
			return fmt.Errorf("ecs: save: world %d is not registered", id)
		}
		if f.saved[id] {
			return fmt.Errorf("ecs: save: world %s passed twice", name)
		}
		f.saved[id] = true
		header.Worlds = append(header.Worlds, SaveWorld{Name: name, Id: id, Storages: w.EcsStorages()})
	}

	if err := enc.Encode(header); err != nil {
		return err
	}
	for _, w := range worlds {
		if err := w.EcsSave(enc, f); err != nil {
			return err
		}
	}
	f.report()
	return nil
}

// Load reads a stream written by Save into the given worlds, which must be
// exactly the saved ones, in any order. The worlds are checked against the
// header before any data is read, so on ErrInvalidSave from that check no
// world is modified.
func Load(dec Decoder, worlds ...SavableWorld) error {
	var header SaveHeader
	if err := dec.Decode(&header); err != nil {
		return err
	}
	if header.Format != SaveFormat {
		return fmt.Errorf("%w: format %d, want %d", ErrInvalidSave, header.Format, SaveFormat)
	}
	if err := CurrentSchema().Check(header.SavedSchema()); err != nil {
		return err
	}

	byName := make(map[string]SavableWorld, len(worlds))
	for _, w := range worlds {
		name, ok := WorldName(w.EcsWorldId())
		if !ok {
			return fmt.Errorf("ecs: load: world %d is not registered", w.EcsWorldId())
		}
		if byName[name] != nil {
			return fmt.Errorf("ecs: load: world %s passed twice", name)
		}
		byName[name] = w
	}
	if len(header.Worlds) != len(worlds) {
		return fmt.Errorf("%w: the save has %d worlds, %d passed to Load", ErrInvalidSave, len(header.Worlds), len(worlds))
	}
	order := make([]SavableWorld, len(header.Worlds))
	for i, hw := range header.Worlds {
		w := byName[hw.Name]
		if w == nil {
			return fmt.Errorf("%w: saved world %s not passed to Load", ErrInvalidSave, hw.Name)
		}
		cur := w.EcsStorages()
		if len(cur) != len(hw.Storages) {
			return fmt.Errorf("%w: world %s has %d storages, the save has %d", ErrInvalidSave, hw.Name, len(cur), len(hw.Storages))
		}
		for j := range cur {
			if cur[j].Name != hw.Storages[j].Name {
				return fmt.Errorf("%w: world %s storage %d is %s, the save has %s", ErrInvalidSave, hw.Name, j, cur[j].Name, hw.Storages[j].Name)
			}
		}
		order[i] = w
	}

	remap := header.IdRemap()
	for _, w := range order {
		if err := w.EcsLoad(dec, remap); err != nil {
			return err
		}
	}
	return nil
}

// SaveFilter rewrites ids in saved data: an id of an entity in a world that
// is not being saved becomes InvalidId. Null and remote ids are kept.
//
// A nil *SaveFilter keeps every id.
type SaveFilter struct {
	saved   map[WorldT]bool
	dropped map[WorldT]int
}

// Id filters one id.
func (f *SaveFilter) Id(id Id) Id {
	if f == nil || id.IsNull() || id.IsRemote() || f.saved[id.GetWorld()] {
		return id
	}
	if f.dropped == nil {
		f.dropped = map[WorldT]int{}
	}
	f.dropped[id.GetWorld()]++
	return InvalidId
}

// Apply filters every id reachable from v, which must be a pointer; it
// follows the same values as IdRemap.Apply. Values that hold no filtered id
// are left alone. Shared values are never modified in place: a slice, map,
// pointer or struct holding a filtered id is replaced with a copy, so the
// world being saved keeps its references.
func (f *SaveFilter) Apply(v any) {
	if f == nil {
		return
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	if nv, changed := rewriteIds(rv.Elem(), f.Id); changed {
		rv.Elem().Set(nv)
	}
}

func (f *SaveFilter) report() {
	worlds := make([]WorldT, 0, len(f.dropped))
	for w := range f.dropped {
		worlds = append(worlds, w)
	}
	slices.Sort(worlds)
	for _, w := range worlds {
		name, ok := WorldName(w)
		if !ok {
			name = fmt.Sprint(w)
		}
		slog.Error("ecs: save: references to a world that is not saved are written as InvalidId",
			"world", name, "refs", f.dropped[w])
	}
}

// rewriteIds returns v with fn applied to every Id reachable from it, and
// whether anything changed. Unchanged parts are shared with v; changed parts
// are fresh copies, v itself is not modified.
func rewriteIds(v reflect.Value, fn func(Id) Id) (reflect.Value, bool) {
	t := v.Type()
	if !containsId(t) {
		return v, false
	}
	switch v.Kind() {
	case reflect.Struct:
		if t == idType {
			id := v.Interface().(Id)
			if n := fn(id); n != id {
				return reflect.ValueOf(n), true
			}
			return v, false
		}
		var out reflect.Value
		for i := range t.NumField() {
			if !t.Field(i).IsExported() {
				continue
			}
			nf, changed := rewriteIds(v.Field(i), fn)
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.New(t).Elem()
				out.Set(v)
			}
			out.Field(i).Set(nf)
		}
		if out.IsValid() {
			return out, true
		}
	case reflect.Array, reflect.Slice:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return v, false
		}
		var out reflect.Value
		for i := range v.Len() {
			ne, changed := rewriteIds(v.Index(i), fn)
			if !changed {
				continue
			}
			if !out.IsValid() {
				if v.Kind() == reflect.Slice {
					out = reflect.MakeSlice(t, v.Len(), v.Len())
					reflect.Copy(out, v)
				} else {
					out = reflect.New(t).Elem()
					out.Set(v)
				}
			}
			out.Index(i).Set(ne)
		}
		if out.IsValid() {
			return out, true
		}
	case reflect.Pointer:
		if v.IsNil() {
			return v, false
		}
		if ne, changed := rewriteIds(v.Elem(), fn); changed {
			p := reflect.New(t.Elem())
			p.Elem().Set(ne)
			return p, true
		}
	case reflect.Map:
		if v.IsNil() {
			return v, false
		}
		type entry struct{ k, e reflect.Value }
		var entries []entry
		changed := false
		it := v.MapRange()
		for it.Next() {
			k, kc := rewriteIds(it.Key(), fn)
			e, ec := rewriteIds(it.Value(), fn)
			changed = changed || kc || ec
			entries = append(entries, entry{k, e})
		}
		if changed {
			out := reflect.MakeMapWithSize(t, len(entries))
			for _, en := range entries {
				out.SetMapIndex(en.k, en.e)
			}
			return out, true
		}
	}
	return v, false
}
