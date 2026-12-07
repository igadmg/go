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
	// EcsPack binds every storage of the world to f (SaveFilter.Bind), so
	// references into it are packed against this world and not against
	// another instance registered for the same world id.
	EcsPack(f *SaveFilter)
	// EcsSave writes the data of every storage, filtering ids with f.
	EcsSave(enc Encoder, f *SaveFilter) error
	// EcsLoad reads what EcsSave wrote, translating ids with remap, and
	// returns the function that puts it into the world. The world is not
	// changed before that function is called.
	EcsLoad(dec Decoder, remap *IdRemap) (commit func(), err error)
}

// StoragesLoader is implemented by a generated world that reads its storage
// sections by name. Load passes the saved storage list, so a storage added
// to the world after the save is left empty instead of making the whole save
// invalid (DF4).
type StoragesLoader interface {
	EcsLoadNamed(dec Decoder, remap *IdRemap, saved []SaveStorage) (func(), error)
}

// LoadHook is implemented by a world that needs to fix its state after a
// load: Load calls OnLoad on every loaded world that has it, once all worlds
// are read, so references between the loaded worlds already resolve. State
// outside the loaded worlds (caches, temporary worlds, handles kept by game
// code) is the hook's business; an error is returned by Load.
//
// A GONE world gets it by declaring the method itself:
//
//	func (w *MainWorld) OnLoad() error { ... }
type LoadHook interface {
	OnLoad() error
}

// Save writes the given worlds into one save stream. Only these worlds are
// saved; every other world is temporary. A reference from saved data to an
// entity of a temporary world is written as InvalidId, as if its field were
// ecs:"transient", and reported with slog.Warn, once per temporary world:
// a field that may refer into a temporary world should be transient, and a
// transient field is not saved.
//
// The save is packed: the live entities of every storage are renumbered
// 1..n and every saved reference is rewritten to match, so a loaded storage
// has no free slots whose generation would be lost. A reference to an entity
// that is no longer alive (stale generation, freed) is written as InvalidId.
// The live worlds are not changed.
//
// Passing the same world twice or an unregistered world is an error.
func Save(enc Encoder, worlds ...SavableWorld) error {
	f := &SaveFilter{saved: map[WorldT]bool{}, packs: map[storageKey][]packEntry{}}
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
	// Bind every saved storage before any data is written: a component
	// may reference a storage saved later.
	for _, w := range worlds {
		w.EcsPack(f)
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
// exactly the saved ones, in any order, each the live instance of its world
// (not destroyed or replaced). A save that names a world twice is
// ErrInvalidSave.
//
// Load is atomic up to the load hooks (DF6): the whole stream is read and
// checked before any world is changed, so after an error from reading (a
// broken or truncated save, ErrInvalidSave) every world is as it was. The
// worlds are then replaced together, and OnLoad runs on each; an error from
// a hook comes after the replace.
//
// A save is packed (see Save), so an entity number above the number of
// entities saved in its storage is ErrInvalidSave: a broken number does
// not size a storage by itself.
func Load(dec Decoder, worlds ...SavableWorld) error {
	var header SaveHeader
	if err := dec.Decode(&header); err != nil {
		return err
	}
	// Format 5 has no component list; its sections are read in the current
	// component order. Format 6 is written now.
	if header.Format != SaveFormat && header.Format != 5 {
		return fmt.Errorf("%w: format %d, want %d", ErrInvalidSave, header.Format, SaveFormat)
	}
	savedSchema := header.SavedSchema()
	if err := CurrentSchema().Check(savedSchema); err != nil {
		return err
	}
	prevSchema := setLoadSchema(&savedSchema)
	defer setLoadSchema(prevSchema)

	byName := make(map[string]SavableWorld, len(worlds))
	for _, w := range worlds {
		name, ok := WorldName(w.EcsWorldId())
		if !ok {
			return fmt.Errorf("ecs: load: world %d is not registered", w.EcsWorldId())
		}
		if byName[name] != nil {
			return fmt.Errorf("ecs: load: world %s passed twice", name)
		}
		// A destroyed instance (or one replaced by a newer New<World>) no
		// longer owns the registered storages: refs decoded from the save
		// would resolve in the live instance, not in the loaded one (D48).
		if WorldInstance(w.EcsWorldId()) != any(w) {
			return fmt.Errorf("ecs: load: world %s is not the live instance (destroyed or replaced)", name)
		}
		byName[name] = w
	}
	if len(header.Worlds) != len(worlds) {
		return fmt.Errorf("%w: the save has %d worlds, %d passed to Load", ErrInvalidSave, len(header.Worlds), len(worlds))
	}
	// Every saved world once, under one id: a repeated world would be read
	// twice while a passed world is left as it was, and a repeated id would
	// map the refs of two worlds onto one.
	seenName := make(map[string]bool, len(header.Worlds))
	seenId := make(map[WorldT]string, len(header.Worlds))
	order := make([]SavableWorld, len(header.Worlds))
	savedStorages := make([][]SaveStorage, len(header.Worlds))
	for i, hw := range header.Worlds {
		if seenName[hw.Name] {
			return fmt.Errorf("%w: world %s saved twice", ErrInvalidSave, hw.Name)
		}
		seenName[hw.Name] = true
		if other, ok := seenId[hw.Id]; ok {
			return fmt.Errorf("%w: worlds %s and %s saved under one id %d", ErrInvalidSave, other, hw.Name, hw.Id)
		}
		seenId[hw.Id] = hw.Name
		w := byName[hw.Name]
		if w == nil {
			return fmt.Errorf("%w: saved world %s not passed to Load", ErrInvalidSave, hw.Name)
		}
		cur := w.EcsStorages()
		if _, ok := w.(StoragesLoader); ok {
			// Added storages are allowed; a saved storage must still exist.
			curByName := make(map[string]bool, len(cur))
			for _, st := range cur {
				curByName[st.Name] = true
			}
			seen := make(map[string]bool, len(hw.Storages))
			for _, st := range hw.Storages {
				if seen[st.Name] {
					return fmt.Errorf("%w: world %s storage %s saved twice", ErrInvalidSave, hw.Name, st.Name)
				}
				seen[st.Name] = true
				if !curByName[st.Name] {
					return fmt.Errorf("%w: world %s has no storage %s", ErrInvalidSave, hw.Name, st.Name)
				}
			}
		} else {
			if len(cur) != len(hw.Storages) {
				return fmt.Errorf("%w: world %s has %d storages, the save has %d", ErrInvalidSave, hw.Name, len(cur), len(hw.Storages))
			}
			for j := range cur {
				if cur[j].Name != hw.Storages[j].Name {
					return fmt.Errorf("%w: world %s storage %d is %s, the save has %s", ErrInvalidSave, hw.Name, j, cur[j].Name, hw.Storages[j].Name)
				}
			}
		}
		order[i] = w
		savedStorages[i] = hw.Storages
	}

	remap := header.IdRemap()
	commits := make([]func(), len(order))
	for i, w := range order {
		var (
			commit func()
			err    error
		)
		if l, ok := w.(StoragesLoader); ok {
			commit, err = l.EcsLoadNamed(dec, remap, savedStorages[i])
		} else {
			commit, err = w.EcsLoad(dec, remap)
		}
		if err != nil {
			return err
		}
		commits[i] = commit
	}
	for _, commit := range commits {
		commit()
	}
	for _, w := range order {
		if h, ok := w.(LoadHook); ok {
			if err := h.OnLoad(); err != nil {
				return err
			}
		}
	}
	return nil
}

// SaveFilter rewrites ids in saved data:
//
//   - an id of an entity in a world that is not being saved becomes
//     InvalidId;
//   - an id of a live entity becomes its packed id (see Save): same
//     generation and flags, the number the entity gets in the save;
//   - an id of an entity that is no longer alive becomes InvalidId.
//
// Null and remote ids are kept, and so are ids whose storage is not
// registered (nothing to pack them against) or, in a filter that packs
// only bound storages, not bound.
//
// A nil *SaveFilter keeps every id. NewSaveFilter returns the filter a
// storage uses when it is saved on its own: it drops no world and packs
// only the storages bound to it.
type SaveFilter struct {
	saved   map[WorldT]bool // nil: every world is saved
	dropped map[WorldT]int
	stale   int
	packs   map[storageKey][]packEntry // nil table: storage not registered

	// onlyBound packs only the ids of bound storages (Bind) and keeps the
	// others as they are, live ids: a save of one storage does not hold the
	// storages it refers to, so their entities keep their numbers.
	onlyBound bool

	// The last table used: ids come in runs of one storage (a storage's own
	// ids, a component's refs), so this skips most map lookups.
	lastKey storageKey
	lastTab []packEntry
	hasLast bool
}

// NewSaveFilter returns a filter that drops no world and packs only the
// ids of the storages bound to it (Bind); ids of other storages are kept as
// they are, live ids. Generated storages use it for a Save of a single
// storage: the storages its refs point into are not in the save and keep
// their entities where they are, so a packed ref would name another entity
// after the load (13.save-format.md, section 7).
func NewSaveFilter() *SaveFilter {
	return &SaveFilter{packs: map[storageKey][]packEntry{}, onlyBound: true}
}

// packer is implemented by every storage through *BaseStorage.
type packer interface {
	packTable() []packEntry
}

// Bind makes s the storage that ids of its (world, type) are packed
// against. Ids of storages that are not bound are packed against the
// storage registered for their (world, type), if any, unless the filter
// packs only bound storages (NewSaveFilter). The first binding of
// a (world, type) wins; the storage must not change until the save is done.
func (f *SaveFilter) Bind(s *BaseStorage) {
	if f == nil || s == nil || f.packs == nil {
		return
	}
	key := storageKey{world: s.world, typ: s.TypeId()}
	if _, ok := f.packs[key]; !ok {
		f.packs[key] = s.packTable()
	}
}

// Id filters one id.
func (f *SaveFilter) Id(id Id) Id {
	if f == nil || id.IsNull() || id.IsRemote() {
		return id
	}
	if f.saved != nil && !f.saved[id.GetWorld()] {
		if f.dropped == nil {
			f.dropped = map[WorldT]int{}
		}
		f.dropped[id.GetWorld()]++
		return InvalidId
	}
	return f.pack(id)
}

// pack returns the packed form of id, or InvalidId for a dead entity.
func (f *SaveFilter) pack(id Id) Id {
	if f.packs == nil {
		return id
	}
	key := storageKey{world: id.GetWorld(), typ: id.GetType()}
	var tab []packEntry
	if f.hasLast && key == f.lastKey {
		tab = f.lastTab
	} else {
		var ok bool
		tab, ok = f.packs[key]
		if !ok {
			// Not bound: the save does not write this storage. Packing
			// against its live table would renumber refs to entities that
			// keep their live numbers after Load, so they would name
			// other entities.
			f.packs[key] = nil
		}
		f.lastKey, f.lastTab, f.hasLast = key, tab, true
	}
	if tab == nil {
		if f.onlyBound {
			// A storage saved on its own: refs out of it stay live ids.
			return id
		}
		// A saved world writes every storage it has (declared and
		// implicit, MakeImplicitStorages), so this is a type the world
		// has no storage of: there is no entity to keep.
		f.stale++
		return InvalidId
	}
	if k := id.GetId(); id.IsAllocated() && k < uint64(len(tab)) {
		// Stored is a flag of the reference, not of the entity.
		if e := tab[k]; e.n != 0 && e.cur == id.Restore() {
			return id.SetId(e.n)
		}
	}
	f.stale++
	return InvalidId
}

// Apply filters every id reachable from v, which must be a pointer; it
// follows the same values as IdRemap.Apply. Values that hold no filtered id
// are left alone. A map entry whose key gets InvalidId is dropped. Shared values are never modified in place: a slice, map,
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
	if f.stale > 0 {
		slog.Debug("ecs: save: references to entities that are no longer alive are written as InvalidId, map entries keyed by them are dropped",
			"refs", f.stale)
	}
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
		// Saved data holds only fields that are not transient (D39: dto
		// fields of save components; a transient field is never saved), so
		// such a reference is a field that should have been transient. It
		// is saved as if it were.
		slog.Warn("ecs: save: references to a world that is not saved are written as InvalidId; mark the fields that hold them ecs:\"transient\"",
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
		// A key whose id is written as InvalidId is dropped with its
		// value (DF12): two such keys would become one, and which value
		// stays would depend on the iteration order. Such an entry is about
		// an entity that is gone, so a load could not use it anyway.
		type entry struct{ k, e reflect.Value }
		var entries []entry
		changed := false
		dead := false
		keyFn := func(id Id) Id {
			n := fn(id)
			if n == InvalidId && id != InvalidId {
				dead = true
			}
			return n
		}
		it := v.MapRange()
		for it.Next() {
			dead = false
			k, kc := rewriteIds(it.Key(), keyFn)
			if dead {
				changed = true
				continue
			}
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
