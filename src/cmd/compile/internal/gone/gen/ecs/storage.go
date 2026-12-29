// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
)

// emitEntities emits the storage of every entity, and the interface of an
// abstract one.
func (p *pkgState) emitEntities() error {
	sink, schema := p.sink, p.schema
	for _, em := range p.entities {
		if em.spec.File == nil {
			sink.Errorf(em.spec.Pos(), "ecs: entity %q has no source file", em.name)
			continue
		}
		if !em.abstract {
			p.resolveSaved(em)
		}
		alias, ok := gone.CodeAlias(em.spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(em.spec.Pos(), "ecs: entity %s: add import %q", em.name, runtimePath)
			continue
		}
		if em.abstract {
			decls, err := gone.ParseGenerated(renderAbstract(em, alias, p.comps))
			if err != nil {
				return fmt.Errorf("ecs: generated abstract entity %s: %w", em.name, err)
			}
			p.outputs = append(p.outputs, gone.Output{File: em.spec.File, Decls: decls})
			continue
		}
		refs := make(map[string]typeHash)
		for _, f := range em.fields {
			if cd := p.componentByName[f.key]; cd != nil && f.fill == nil {
				refs[f.name] = cd.hash
			}
		}
		full := p.pkg + "." + em.name
		entry, _ := schema.add(full, kindArchetype, entityDescFields(p.pkg, em), refs)
		p.descVars = append(p.descVars, "_"+em.name+"Desc")
		decls, err := gone.ParseGenerated(renderStorage(p, em, alias, full, entry))
		if err != nil {
			return fmt.Errorf("ecs: generated storage for %s: %w", em.name, err)
		}
		p.outputs = append(p.outputs, gone.Output{File: em.spec.File, Decls: decls})
	}

	return nil
}

// baseFullName is the full name of the base of em, an entity of package pkg:
// "" without one.
func baseFullName(em *entityMeta, pkg string) string {
	if len(em.chain) == 0 {
		return ""
	}
	base := em.chain[0].meta
	if base.imported {
		pkg = base.pkgPath
	}
	return pkg + "." + base.name
}

func renderStorage(p *pkgState, em *entityMeta, alias, fullName string, entry schemaEntry) string {
	name := em.name
	storage := gone.StorageTypeName(name)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	gone.Line(&b, em.spec.Pos())

	fmt.Fprintf(&b, "var _%sType = %s.TypeId{Name: %q, Version: %d}\n\n", name, alias, fullName, entry.Version)
	// The exported type id, for task barriers (D54): task.Read(X_Type.Id).
	fmt.Fprintf(&b, "var %s_Type = &_%sType\n\n", name, name)

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindArchetype", entry, entityDescFields(p.pkg, em), baseFullName(em, p.pkg), p.componentsOf(em)))

	fmt.Fprintf(&b, "func (s *%s) EcsDesc() *%s.TypeDesc {\n\treturn _%sDesc\n}\n\n", storage, alias, name)

	fmt.Fprintf(&b, "func (e %s) EcsFields() []any {\n", name)
	if len(em.fields) == 0 {
		b.WriteString("\treturn nil\n}\n\n")
	} else {
		b.WriteString("\treturn []any{")
		for i, f := range em.fields {
			if i > 0 {
				b.WriteString(", ")
			}
			if f.fill != nil {
				b.WriteString("&") // as for a query (D130)
			}
			b.WriteString("e." + f.name)
		}
		b.WriteString("}\n}\n\n")
	}

	fmt.Fprintf(&b, "type %s struct {\n\t*%s.BaseStorage\n\tworld %s.WorldT\n", storage, alias, alias)
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t%s %s.ComponentStorage[%s]\n", c.field, alias, c.expr)
	}
	b.WriteString("}\n\n")

	// Storages are created up front: by New<World>() through SetWorld, or by
	// New<X>Storage() for a storage outside any world. Make, Enum, Save and
	// the rest rely on BaseStorage being there; a zero storage that no
	// constructor touched is not usable.
	fmt.Fprintf(&b, "func New%s() *%s {\n\ts := &%s{}\n\ts.initBase()\n\treturn s\n}\n\n", storage, storage, storage)

	fmt.Fprintf(&b, "func (s *%s) initBase() {\n", storage)
	fmt.Fprintf(&b, "\tif _%sType.Id == 0 {\n", name)
	b.WriteString("\t\tRegisterWorld()\n\t}\n")
	fmt.Fprintf(&b, "\tif s.BaseStorage == nil {\n")
	fmt.Fprintf(&b, "\t\tb := %s.MakeBaseStorageWorld(_%sType.Id, s.world)\n", alias, name)
	b.WriteString("\t\ts.BaseStorage = &b\n")
	// No registration here: New<X>Storage() makes a storage outside any
	// world, and registering it under world 0 would take over the binding of
	// the real world 0 (store-less refs would resolve into it). A world binds
	// its storages through SetWorld, once, on creation: RegisterStorage copies
	// the storage table of the world, so it must stay off the Make path.
	// A rare entity (D41) gets pages sized for its expected count, set
	// before any component is reserved.
	if em.rare > 0 {
		for _, c := range em.components {
			fmt.Fprintf(&b, "\t\ts.%s.SetRare(%d)\n", c.field, em.rare)
		}
	}
	b.WriteString("\t}\n}\n\n")

	// Storage accessors by world: a package that builds or queries entities
	// does not have to write the (world, type) lookup by hand. In returns nil
	// for a world that has no such storage; InOrCreate binds a fresh one.
	fmt.Fprintf(&b, "func %sIn(w %s.WorldT) *%s {\n", storage, alias, storage)
	fmt.Fprintf(&b, "\ts, _ := %s.StorageFor(w, %s_Type.Id).(*%s)\n\treturn s\n}\n\n", alias, name, storage)

	fmt.Fprintf(&b, "func %sInOrCreate(w %s.WorldT) *%s {\n", storage, alias, storage)
	fmt.Fprintf(&b, "\tif s, ok := %s.StorageFor(w, %s_Type.Id).(*%s); ok {\n\t\treturn s\n\t}\n", alias, name, storage)
	fmt.Fprintf(&b, "\ts := New%s()\n\ts.SetWorld(w)\n\treturn s\n}\n\n", storage)

	fmt.Fprintf(&b, "func (s *%s) TypeName() string {\n\treturn _%sType.Name\n}\n\n", storage, name)
	fmt.Fprintf(&b, "func (s *%s) SetWorld(world %s.WorldT) {\n", storage, alias)
	// Moving a bound storage to another world drops its old binding (a
	// tombstone, D48); for a storage that was never bound it does nothing.
	// RegisterStorage hands a new instance of a destroyed world the id state
	// of the old one, so refs into the old instance stay stale.
	b.WriteString("\tif s.BaseStorage != nil && s.world != world {\n")
	fmt.Fprintf(&b, "\t\t%s.UnregisterStorage(s.world, s.TypeId(), s)\n\t}\n", alias)
	b.WriteString("\ts.world = world\n")
	b.WriteString("\ts.initBase()\n")
	b.WriteString("\ts.BaseStorage.SetWorld(world)\n")
	fmt.Fprintf(&b, "\t%s.RegisterStorage(world, s)\n}\n\n", alias)
	fmt.Fprintf(&b, "func (s *%s) Version() int {\n\treturn _%sDesc.Version\n}\n\n", storage, name)
	var comps []string
	for _, c := range em.components {
		if c.save {
			comps = append(comps, strconv.Quote(c.fullName))
		}
	}
	fmt.Fprintf(&b, "func (s *%s) EcsSaveStorage() %s.SaveStorage {\n", storage, alias)
	fmt.Fprintf(&b, "\treturn %s.SaveStorage{Name: s.TypeName(), Version: s.Version(), Hash: s.EcsDesc().Fingerprint(), Components: []string{%s}}\n}\n\n", alias, strings.Join(comps, ", "))
	fmt.Fprintf(&b, "func (s *%s) ClearAll() {\n\ts.Reset()\n}\n\n", storage)

	renderMake(&b, em)

	fmt.Fprintf(&b, "func (s *%s) entityAt(id %s.Id) %s {\n", storage, alias, name)
	renderEntity(&b, em, alias, p.comps, "")
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Enum() func(yield func(%s) bool) {\n", storage, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)
	if len(em.components) > 0 || em.dims > 0 {
		renderEnumRuns(&b, em, alias, p.comps, "EntityRuns()")
		b.WriteString("\t}\n}\n\n")
		if len(em.components) > 0 {
			renderPagesAt(&b, em, alias)
		}
		renderCells(&b, em, alias)
	} else {
		b.WriteString("\t\tfor id := range s.EntityIds() {\n")
		b.WriteString("\t\t\tif !yield(s.entityAt(id)) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")
	}

	// Enum of a part of the storage, for the query sources that ecs.Each
	// walks from several goroutines (D124).
	fmt.Fprintf(&b, "func (s *%s) EnumPart(part %s.Part) func(yield func(%s) bool) {\n", storage, alias, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)
	renderEnumRuns(&b, em, alias, p.comps, "EntityRunsOf(part)")
	b.WriteString("\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Len() int {\n", storage)
	b.WriteString("\treturn int(s.EntitiesCount())\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Each(fn func(%s)) {\n", storage, name)
	b.WriteString("\tfor e := range s.Enum() {\n\t\tfn(e)\n\t}\n}\n\n")

	// EcsItems is Enum for code that does not know the entity type (debug
	// tools walking every storage of a world): each live entity with its id,
	// the entity as any. Without it such code drives Enum by reflection.
	fmt.Fprintf(&b, "func (s *%s) EcsItems() func(yield func(%s.Id, any) bool) {\n", storage, alias)
	fmt.Fprintf(&b, "\treturn func(yield func(%s.Id, any) bool) {\n", alias)
	b.WriteString("\t\tfor id := range s.EntityIds() {\n")
	b.WriteString("\t\t\tif !yield(id, s.entityAt(id)) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")

	// EcsItem is load for such code: ecs.Interface.
	fmt.Fprintf(&b, "func (s *%s) EcsItem(id %s.Id) (any, bool) {\n\treturn s.load(id)\n}\n\n", storage, alias)

	renderStorageInterface(&b, em, alias)
	renderRef(&b, em, alias, p.comps)
	renderStorageAs(&b, em, alias)

	fmt.Fprintf(&b, "func (s *%s) load(id %s.Id) (%s, bool) {\n", storage, alias, name)
	renderLoad(&b, em, alias, p.comps)
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (s *%s) release(id %s.Id) bool {\n", storage, alias)
	// FreeEntity frees an ordinary entity or, given the first id of a block,
	// the whole block. A stale id or another block member frees nothing.
	// The Loc is taken first: a freed block gives its page back (D63).
	if len(em.components) > 0 {
		b.WriteString("\tloc := s.Loc(id)\n")
	}
	b.WriteString("\tif s.BaseStorage.FreeEntity(id) == 0 {\n\t\treturn false\n\t}\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.FreeAt(loc)\n", c.field)
	}
	b.WriteString("\treturn true\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Free(e %s) bool {\n", storage, name)
	b.WriteString("\treturn s.release(e.Id)\n}\n\n")

	// EcsCompact moves the components to their packed slots (PackWorlds):
	// new slot j gets old slot perm[j].
	fmt.Fprintf(&b, "func (s *%s) EcsCompact(perm []int) {\n", storage)
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t%s.CompactColumn(&s.%s, perm)\n", alias, c.field)
	}
	b.WriteString("}\n\n")

	// A storage is saved and loaded only as a part of its worlds (ecs.Save,
	// ecs.Load, D68): the save header, the shared id remap and the packing
	// belong to the worlds. SaveFiltered and EcsLoadPrepareNamed are the
	// storage's sections of the world's EcsSave and EcsLoadNamed.
	//
	// SaveFiltered writes the storage, packed already, in the dense form of
	// a save (D61): its ids and the ids inside components go through filter,
	// which numbers them without holes, drops refs to worlds that are not
	// saved and copies what it changes; a nil filter keeps every world.
	fmt.Fprintf(&b, "func (s *%s) SaveFiltered(w %s.Encoder, filter *%s.SaveFilter) error {\n", storage, alias, alias)
	b.WriteString("\tids := make([]" + alias + ".Id, 0, s.Len())\n")
	b.WriteString("\tfor id := range s.EntityIds() {\n\t\tids = append(ids, id)\n\t}\n")
	// ids stay the live ones (components are read through them); the save
	// gets their dense form.
	b.WriteString("\tsaved := make([]" + alias + ".Id, len(ids))\n")
	b.WriteString("\tfor j, id := range ids {\n\t\tsaved[j] = filter.Id(id)\n\t}\n")
	b.WriteString("\tif err := w.Encode(saved); err != nil {\n\t\treturn err\n\t}\n")
	// The block layout (format 4): the tail of saved holds the members of
	// these blocks, so a load restores them as blocks.
	b.WriteString("\tif err := w.Encode(s.SavedBlocks()); err != nil {\n\t\treturn err\n\t}\n")
	// Only ecs:"save" components are written, each as a slice of its DTO
	// (D39); the others are zero after a load.
	hasSaved := false
	for i, c := range em.components {
		if !c.save {
			continue
		}
		hasSaved = true
		fmt.Fprintf(&b, "\tvals%d := make([]%s, len(ids))\n", i, c.dto)
		fmt.Fprintf(&b, "\tfor j, id := range ids {\n\t\tvals%d[j] = s.%s.At(s.Loc(id)).Dto()\n\t}\n", i, c.field)
		fmt.Fprintf(&b, "\t%s.FilterSaved(vals%d, filter)\n", alias, i)
		fmt.Fprintf(&b, "\tif err := w.Encode(vals%d); err != nil {\n\t\treturn err\n\t}\n", i)
	}
	b.WriteString("\treturn nil\n}\n\n")

	// EcsLoadPrepareNamed reads what SaveFiltered wrote without changing the
	// storage and returns the function that puts it in (DF6): ecs.Load reads every
	// storage first, so a broken save leaves the worlds as they were. Ids of
	// the storage itself, blocks included, are rebound to it by
	// PrepareRestore, with new numbers (a load reissues ids, D61), and the
	// mapping from the saved ids is added to remap. Ids inside components
	// (refs to other entities) are translated with remap when the load
	// commits: by then every storage of the save has added its mapping.
	fmt.Fprintf(&b, "func (s *%s) EcsLoadPrepareNamed(w %s.Decoder, remap *%s.IdRemap, saved %s.SaveStorage) (func(), error) {\n", storage, alias, alias, alias)
	b.WriteString("\tremap = remap.OrLocal()\n")
	b.WriteString("\tvar ids []" + alias + ".Id\n")
	b.WriteString("\tif err := w.Decode(&ids); err != nil {\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tvar blocks []int\n")
	b.WriteString("\tif err := w.Decode(&blocks); err != nil {\n\t\treturn nil, err\n\t}\n")
	// decode renders the DTO read of one saved component. The slices are
	// read in the save's component order, so an unknown (removed) section
	// can be skipped at the right position.
	decode := func(indent string, i int, c componentMeta) string {
		var d strings.Builder
		fmt.Fprintf(&d, "%sif err := %s.DecodeMigrated(w, %q, &vals%d); err != nil {\n", indent, alias, c.fullName, i)
		fmt.Fprintf(&d, "%s\treturn nil, err\n%s}\n", indent, indent)
		fmt.Fprintf(&d, "%sif len(vals%d) != len(ids) {\n%s\treturn nil, %s.ErrInvalidSave\n%s}\n", indent, i, indent, alias, indent)
		return d.String()
	}
	for i, c := range em.components {
		if c.save {
			fmt.Fprintf(&b, "\tvar vals%d []%s\n\tpresent%d := false\n", i, c.dto, i)
		}
	}
	// Sections are read in the order the save lists them (format 6, D74):
	// a section the storage no longer saves is skipped, a component the
	// save lacks loads as zero.
	b.WriteString("\tfor _, name := range saved.Components {\n\t\tswitch name {\n")
	for i, c := range em.components {
		if !c.save {
			continue
		}
		fmt.Fprintf(&b, "\t\tcase %q:\n\t\t\tpresent%d = true\n", c.fullName, i)
		b.WriteString(decode("\t\t\t", i, c))
	}
	b.WriteString("\t\tdefault:\n\t\t\tif err := " + alias + ".SkipMigrated(w, name); err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n\t\t}\n\t}\n")
	for i, c := range em.components {
		if !c.save {
			continue
		}
		fmt.Fprintf(&b, "\tif !present%d {\n\t\tvals%d = make([]%s, len(ids))\n\t}\n", i, i, c.dto)
	}
	b.WriteString("\trestored, err := s.BaseStorage.PrepareRestore(ids, blocks, remap)\n")
	b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\treturn func() {\n")
	for i, c := range em.components {
		if c.save {
			fmt.Fprintf(&b, "\t\t%s.RemapLoaded(vals%d, remap)\n", alias, i)
		}
	}
	b.WriteString("\t\ts.Reset()\n")
	b.WriteString("\t\ts.BaseStorage.CommitRestore(restored)\n")
	if len(em.components) > 0 {
		if hasSaved {
			b.WriteString("\t\tfor i, id := range ids {\n")
		} else {
			b.WriteString("\t\tfor _, id := range ids {\n")
		}
		b.WriteString("\t\t\tloc := s.Loc(id)\n")
		for i, c := range em.components {
			fmt.Fprintf(&b, "\t\t\ts.%s.ReserveAt(loc)\n", c.field)
			if c.save {
				fmt.Fprintf(&b, "\t\t\ts.%s.At(loc).FromDto(vals%d[i])\n", c.field, i)
			}
		}
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t}, nil\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Reset() {\n", storage)
	b.WriteString("\ts.FreeAll()\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.Clear()\n", c.field)
	}
	b.WriteString("}\n\n")

	return b.String()
}

// renderMake writes Make. An entity with computed fields is made only as a
// block of the sizes that its cell has (D131).
func renderMake(b *strings.Builder, em *entityMeta) {
	name, storage := em.name, gone.StorageTypeName(em.name)
	if em.dims > 0 {
		sizes := makeParams(em.dims)
		fmt.Fprintf(b, "func (s *%s) Make(%s int) %s {\n", storage, sizes, name)
		fmt.Fprintf(b, "\tblock := s.ForgeBlockShape(%s)\n", sizes)
		if len(em.components) > 0 {
			b.WriteString("\tloc := s.Loc(block)\n")
			for _, c := range em.components {
				fmt.Fprintf(b, "\ts.%s.NewBlock(loc)\n", c.field)
			}
		}
		b.WriteString("\treturn s.entityAt(block)\n}\n\n")
		return
	}
	fmt.Fprintf(b, "func (s *%s) Make(size ...int) %s {\n", storage, name)
	b.WriteString("\tif len(size) > 1 {\n")
	fmt.Fprintf(b, "\t\tpanic(\"ecs: %s.Make: at most one block size\")\n", name)
	b.WriteString("\t}\n")
	b.WriteString("\tif len(size) == 1 {\n")
	b.WriteString("\t\tn := size[0]\n")
	b.WriteString("\t\tif n <= 0 {\n")
	fmt.Fprintf(b, "\t\t\tpanic(\"ecs: %s.Make: block size must be positive\")\n", name)
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tblock := s.ForgeBlock(n)\n")
	if len(em.components) > 0 {
		// A block gets a page of its own in every column (D63).
		b.WriteString("\t\tloc := s.Loc(block)\n")
		for _, c := range em.components {
			fmt.Fprintf(b, "\t\ts.%s.NewBlock(loc)\n", c.field)
		}
	}
	b.WriteString("\t\treturn s.entityAt(block)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tid := s.ForgeId()\n")
	if len(em.components) > 0 {
		b.WriteString("\tloc := s.Loc(id)\n")
		for _, c := range em.components {
			fmt.Fprintf(b, "\ts.%s.ReserveAt(loc)\n", c.field)
			fmt.Fprintf(b, "\t*s.%s.At(loc) = *new(%s)\n", c.field, c.expr)
		}
	}
	b.WriteString("\treturn s.entityAt(id)\n}\n\n")
}
