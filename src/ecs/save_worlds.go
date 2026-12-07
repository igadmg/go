// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"log/slog"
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
// Save packs every world in place first (PackWorlds, D60, D61), temporary
// ones too, and every id of world data is rewritten to match; a reference
// to an entity that is no longer alive becomes InvalidId. The save is
// dense: SaveFilter numbers the entities of each storage without holes,
// the ordinary ones first and the block members after them. Entity
// values and component pointers taken before Save are stale after it: call
// it between frames.
//
// Passing the same world twice, an unregistered world or a world that is
// not the live instance of its world (destroyed, D48) is an error.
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
		// One live instance per world (D48): a destroyed one has no
		// registered storages, and refs into it would be packed against
		// whatever New<World> created after it.
		if WorldInstance(id) != any(w) {
			return fmt.Errorf("ecs: save: world %s is not the live instance (destroyed)", name)
		}
		f.saved[id] = true
		header.Worlds = append(header.Worlds, SaveWorld{Name: name, Id: id, Storages: w.EcsStorages()})
	}

	PackWorlds()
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
				if curByName[st.Name] {
					continue
				}
				// A removed type: its section is skipped (R5), if the
				// program says so and the save lists its components.
				if !IsRemovedStorage(st.Name) {
					return errRemovedStorage(hw.Name, st.Name)
				}
				if header.Format < 6 {
					return fmt.Errorf("%w: world %s storage %s was removed, and a format %d save cannot skip it", ErrInvalidSave, hw.Name, st.Name, header.Format)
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

// SaveFilter turns the ids of saved data into their saved form. A save is
// dense (D61): in each storage the ordinary entities are numbered 1..p in
// their order and the members of the live blocks p+1.. after them, one
// block after another, all of generation 1; the live numbers may have
// holes (blocks do not move on a pack), the saved ones do not. A reference
// into a world that is not saved is written as InvalidId, as if its field
// were ecs:"transient", and counted for the report. Save has packed the
// worlds already (PackWorlds), so every other id of world data names a live
// entity. A nil *SaveFilter keeps every world and only renumbers.
type SaveFilter struct {
	saved   map[WorldT]bool // nil: every world is saved
	dropped map[WorldT]int
	layouts map[storageKey]*denseLayout
}

// Id filters one id.
func (f *SaveFilter) Id(id Id) Id {
	n := f.peek(id)
	if n == InvalidId && id != InvalidId && f != nil && f.saved != nil && !f.saved[id.GetWorld()] {
		if f.dropped == nil {
			f.dropped = map[WorldT]int{}
		}
		f.dropped[id.GetWorld()]++
	}
	return n
}

// peek is Id without counting the dropped refs.
func (f *SaveFilter) peek(id Id) Id {
	if id.IsNull() || id.IsRemote() {
		return id
	}
	if f != nil && f.saved != nil && !f.saved[id.GetWorld()] {
		return InvalidId
	}
	return f.layout(id).savedId(id)
}

// layout returns the dense layout of the storage of id, cached per save.
func (f *SaveFilter) layout(id Id) *denseLayout {
	key := storageKey{world: id.GetWorld(), typ: id.GetType()}
	if f != nil {
		if l, ok := f.layouts[key]; ok {
			return l
		}
	}
	var l *denseLayout
	if b, ok := StorageFor(key.world, key.typ).(interface{ EcsBase() *BaseStorage }); ok {
		l = b.EcsBase().denseLayout()
	}
	if f != nil {
		if f.layouts == nil {
			f.layouts = map[storageKey]*denseLayout{}
		}
		f.layouts[key] = l
	}
	return l
}

// denseLayout maps the live ids of a packed storage to their saved ids.
type denseLayout struct {
	base     *BaseStorage
	plain    int // the live ordinary entities: state slots 0..plain-1 (packed)
	blocks   []denseBlock
	identity bool // every saved id is the live one
}

// denseBlock is a live block and the saved number of its first member.
type denseBlock struct {
	start, length, at int
}

// denseLayout returns the saved layout of s, which is packed.
func (s *BaseStorage) denseLayout() *denseLayout {
	l := &denseLayout{base: s}
	for _, id := range s.States {
		if !id.IsAllocated() || id.IsStored() {
			break
		}
		l.plain++
	}
	l.identity = l.plain == 0 || s.slot(MakeIdGenWorld(l.plain, s.typeId, s.world, 0, 0)) == l.plain-1
	at := l.plain + 1
	for i := range s.blocks {
		b := &s.blocks[i]
		if b.free {
			continue
		}
		l.blocks = append(l.blocks, denseBlock{start: b.start, length: b.length, at: at})
		if b.start != at {
			l.identity = false
		}
		at += b.length
	}
	return l
}

// savedId returns the saved id of the live id, or InvalidId for an id that
// names no live entity of the storage. An id of no storage (a nil l) is
// kept: PackWorlds has made every such id of world data InvalidId.
func (l *denseLayout) savedId(id Id) Id {
	if l == nil {
		return id
	}
	s := l.base
	if !s.IsCurrent(id.Restore()) {
		return InvalidId
	}
	if l.identity {
		return id
	}
	n := int(id.GetId())
	var dense int
	if slot := s.slot(id); slot >= 0 {
		dense = slot + 1
	} else {
		i, _ := slices.BinarySearchFunc(l.blocks, n, func(b denseBlock, n int) int { return b.start + b.length - 1 - n })
		if i >= len(l.blocks) || n < l.blocks[i].start {
			return InvalidId
		}
		dense = l.blocks[i].at + n - l.blocks[i].start
	}
	return id.SetId(uint64(dense))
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
		// Saved data holds only fields that are not transient (D39: dto
		// fields of save components; a transient field is never saved), so
		// such a reference is a field that should have been transient. It
		// is saved as if it were.
		slog.Warn("ecs: save: references to a world that is not saved are written as InvalidId; mark the fields that hold them ecs:\"transient\"",
			"world", name, "refs", f.dropped[w])
	}
}
