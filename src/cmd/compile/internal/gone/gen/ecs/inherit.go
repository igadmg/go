// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Inheritance of entities and components (D35, doc/11.inheritance.md).
//
// A component embeds another component by value; an entity embeds one base
// entity of the same package. A subclass entity has all fields of its base;
// a field of the same name overrides a virtual or abstract field of the
// base with the same component or a subclass of it. The storage of a
// subclass keeps the overriding type in the column, and the embedded base
// of an entity value points into the embedded part of that component, so
// the data is shared:
//
//	e.View = s.compSubScreenView.Item(index)
//	e.ScreenEntity.View = &e.View.ScreenView

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// fieldDecl is one level of a chain that declares a field: the selector path
// from the entity value to that level ("" for the entity itself,
// ".ScreenEntity" for its base) and the component key declared there.
type fieldDecl struct {
	prefix string
	key    string
}

// ancestor is a base entity of an entity with the selector path to its
// embedded value.
type ancestor struct {
	meta   *entityMeta
	prefix string
}

// superRef is a component embedded, directly or not, in another one, with
// the selector path to it (".SubView.ScreenView").
type superRef struct {
	key  string
	path string
}

// componentSupers returns, for every local struct, the components it embeds
// by value, transitively. The embeddings of an imported struct come from
// imported (export data); it may return nil when that is not available.
func componentSupers(decls map[string]*syntax.TypeDecl, files map[string]*syntax.File, imported func(key string) []superRef) map[string][]superRef {
	out := make(map[string][]superRef)
	var visit func(name string, visiting map[string]bool) []superRef
	visit = func(name string, visiting map[string]bool) []superRef {
		if refs, ok := out[name]; ok {
			return refs
		}
		td := decls[name]
		if td == nil || visiting[name] {
			return nil
		}
		visiting[name] = true
		defer delete(visiting, name)
		st, _ := td.Type.(*syntax.StructType)
		var refs []superRef
		if st != nil {
			for _, f := range st.FieldList {
				if f == nil || f.Name != nil {
					continue
				}
				switch t := f.Type.(type) {
				case *syntax.Name:
					refs = append(refs, superRef{key: t.Value, path: "." + t.Value})
					for _, r := range visit(t.Value, visiting) {
						refs = append(refs, superRef{key: r.key, path: "." + t.Value + r.path})
					}
				case *syntax.SelectorExpr:
					if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil {
						key := importKey(files[name], pkg.Value, t.Sel.Value)
						refs = append(refs, superRef{key: key, path: "." + t.Sel.Value})
						for _, r := range imported(key) {
							refs = append(refs, superRef{key: r.key, path: "." + t.Sel.Value + r.path})
						}
					}
				}
			}
		}
		out[name] = refs
		return refs
	}
	for name := range decls {
		visit(name, map[string]bool{})
	}
	return out
}

// superPath reports whether component sub is sup or embeds it, and the
// selector path from a sub value to the embedded sup.
func superPath(supers map[string][]superRef, sub, sup string) (string, bool) {
	if sub == sup {
		return "", true
	}
	for _, r := range supers[sub] {
		if r.key == sup {
			return r.path, true
		}
	}
	return "", false
}

// ownEntity is an entity before flattening: its own named fields and the
// base it embeds.
type ownEntity struct {
	fields []entityField
	base   string
	ext    *entityMeta // a base entity of another package
}

// isRuntimeMarker reports an embedded ecs.MetaTag/ecs.Archetype/ecs.Query:
// lowering adds them, and a package migrating from the annotated form may
// have written them itself.
func isRuntimeMarker(t syntax.Expr) bool {
	var name string
	switch t := t.(type) {
	case *syntax.Name:
		name = t.Value
	case *syntax.SelectorExpr:
		if t.Sel != nil {
			name = t.Sel.Value
		}
	}
	return name == "MetaTag" || name == "Archetype" || name == "Query"
}

// checkEmbedded validates the embedded fields of an entity: runtime markers
// and one base entity are allowed (D35). It returns the local base name or
// the base entity of another package, resolved through ext.
func checkEmbedded(spec *gone.Spec, entityNames map[string]bool, ext *importedTypes, sink gone.Sink) (string, *entityMeta) {
	var bases []string
	local, imported := "", (*entityMeta)(nil)
	for _, f := range spec.Struct.FieldList {
		if f == nil || f.Name != nil || isRuntimeMarker(f.Type) {
			continue
		}
		switch t := f.Type.(type) {
		case *syntax.Name:
			if entityNames[t.Value] {
				bases = append(bases, t.Value)
				local = t.Value
				continue
			}
		case *syntax.SelectorExpr:
			pkg, ok := t.X.(*syntax.Name)
			if !ok || t.Sel == nil {
				break
			}
			if ext.imports == nil {
				sink.Errorf(f.Pos(), "ecs: entity %s: embedded %s: the export data of its package is not available (D35)", spec.Name(), syntax.String(f.Type))
				continue
			}
			if em := ext.entity(importKey(spec.File, pkg.Value, t.Sel.Value), spec.File, f.Pos()); em != nil {
				bases = append(bases, syntax.String(f.Type))
				imported = em
				continue
			}
		}
		sink.Errorf(f.Pos(), "ecs: entity %s: embedded field %s is not an entity; only a base entity can be embedded (D35)", spec.Name(), syntax.String(f.Type))
	}
	if len(bases) > 1 {
		sink.Errorf(spec.Pos(), "ecs: entity %s embeds entities %s; an entity has one base (D35)", spec.Name(), strings.Join(bases, ", "))
		return "", nil
	}
	return local, imported
}

// flattenEntity sets em.fields to the fields of em's base followed by its
// own new fields, applying overrides, and reports the rules of D35 §2.
func flattenEntity(em *entityMeta, own ownEntity, base *entityMeta, supers map[string][]superRef, sink gone.Sink) {
	var fields []entityField
	index := map[string]int{}
	if base != nil {
		for _, bf := range base.fields {
			f := bf
			f.decls = make([]fieldDecl, len(bf.decls))
			for i, d := range bf.decls {
				f.decls[i] = fieldDecl{prefix: "." + base.name + d.prefix, key: d.key}
			}
			index[f.name] = len(fields)
			fields = append(fields, f)
		}
	}
	for _, o := range own.fields {
		o.abstract = o.flags&flagAbstract != 0
		o.save = o.flags&flagSave != 0
		if i, ok := index[o.name]; ok {
			bf := fields[i]
			if !bf.overridable {
				sink.Errorf(em.pos(), "ecs: entity %s field %s overrides non-virtual %s.%s (mark it ecs:\"virtual\" or ecs:\"abstract\") (D35)", em.name, o.name, base.name, o.name)
				continue
			}
			if _, ok := superPath(supers, o.key, bf.key); !ok || !o.pointer || !bf.pointer {
				sink.Errorf(em.pos(), "ecs: entity %s field %s: %s does not embed %s, cannot override %s.%s (D35)", em.name, o.name, fieldTypeString(o.expr, o.pointer), fieldTypeString(bf.expr, bf.pointer), base.name, o.name)
				continue
			}
			o.overridable = true
			// An override keeps the base field saved (mengine: the tag
			// is repeated on overrides, but forgetting it loses data).
			o.save = o.save || bf.save
			o.decls = append([]fieldDecl{{key: o.key}}, bf.decls...)
			fields[i] = o
			continue
		}
		o.overridable = o.flags&(flagVirtual|flagAbstract) != 0
		o.decls = []fieldDecl{{key: o.key}}
		index[o.name] = len(fields)
		fields = append(fields, o)
	}
	em.fields = fields
	if base != nil {
		em.chain = append([]ancestor{{meta: base, prefix: "." + base.name}}, prefixed(base.chain, "."+base.name)...)
	}
}

func prefixed(chain []ancestor, prefix string) []ancestor {
	out := make([]ancestor, len(chain))
	for i, a := range chain {
		out[i] = ancestor{meta: a.meta, prefix: prefix + a.prefix}
	}
	return out
}

// storeType is the type of the entity's _store field and of its ref's store.
func storeType(em *entityMeta) string {
	if em.info.HasStorageInterface() {
		return gone.StorageInterfaceName(em.name)
	}
	return "*" + gone.StorageTypeName(em.name)
}

// renderBaseAssignments writes, into the body of entityAt, what fills the
// embedded bases of e: their _store, and the overridden fields, which point
// into the embedded part of the overriding component.
func renderBaseAssignments(b *strings.Builder, em *entityMeta, supers map[string][]superRef) {
	for _, a := range em.chain {
		if a.meta.imported {
			break // the rest of the chain is imported too: _store is unexported
		}
		fmt.Fprintf(b, "\te%s._store = s\n", a.prefix)
	}
	for _, f := range em.fields {
		for _, d := range f.decls[1:] {
			if path, _ := superPath(supers, f.decls[0].key, d.key); path != "" {
				fmt.Fprintf(b, "\te%s.%s = &e.%s%s\n", d.prefix, f.name, f.name, path)
			} else {
				fmt.Fprintf(b, "\te%s.%s = e.%s\n", d.prefix, f.name, f.name)
			}
		}
	}
}

// renderStorageInterface declares <Entity>StorageI: the storage of the
// entity itself and of every subclass implements it. Every entity has one,
// since a subclass may live in a package the base does not know (D35).
func renderStorageInterface(b *strings.Builder, em *entityMeta, alias string) {
	fmt.Fprintf(b, "type %s interface {\n", gone.StorageInterfaceName(em.name))
	if len(em.chain) > 0 {
		base := em.chain[0].meta
		fmt.Fprintf(b, "\t%s%s\n", base.qual, gone.StorageInterfaceName(base.name))
	}
	fmt.Fprintf(b, "\tAs%s(id %s.Id) (%s, bool)\n", em.name, alias, em.name)
	fmt.Fprintf(b, "\tReleaseId(id %s.Id) bool\n", alias)
	b.WriteString("}\n\n")
}

// renderStorageAs writes As<Base> for every ancestor (and As<Entity> for a
// base entity) and ReleaseId, so the storage implements the interfaces of
// its bases.
func renderStorageAs(b *strings.Builder, em *entityMeta, alias string) {
	storage := gone.StorageTypeName(em.name)
	fmt.Fprintf(b, "func (s *%s) As%s(id %s.Id) (%s, bool) {\n\treturn s.load(id)\n}\n\n", storage, em.name, alias, em.name)
	for _, a := range em.chain {
		fmt.Fprintf(b, "func (s *%s) As%s(id %s.Id) (%s, bool) {\n", storage, a.meta.name, alias, a.meta.typeName())
		b.WriteString("\te, ok := s.load(id)\n")
		fmt.Fprintf(b, "\tif !ok {\n\t\treturn %s{}, false\n\t}\n", a.meta.typeName())
		fmt.Fprintf(b, "\treturn e%s, true\n}\n\n", a.prefix)
	}
	fmt.Fprintf(b, "func (s *%s) ReleaseId(id %s.Id) bool {\n\treturn s.release(id)\n}\n\n", storage, alias)
}

// renderRef writes the typed ref of an entity. A base or abstract entity's
// ref reaches the storage through <Entity>StorageI, so it resolves an
// entity of a subclass as well.
func renderRef(b *strings.Builder, em *entityMeta, alias string) {
	name := em.name
	store := storeType(em)
	iface := em.info.HasStorageInterface()

	fmt.Fprintf(b, "type %sRef struct {\n\tId %s.Id\n\tstore %s\n}\n\n", name, alias, store)

	fmt.Fprintf(b, "func (e %s) Ref() %sRef {\n", name, name)
	b.WriteString("\treturn " + name + "Ref{Id: e.Id, store: e._store}\n}\n\n")

	// The Id (world + type) is the source of truth; store is only a cache.
	// It is nil for a ref decoded from a save or built as XRef{Id: id}, so
	// both Get and Release resolve the storage through the registry.
	fmt.Fprintf(b, "func (r %sRef) ecsStore() %s {\n", name, store)
	b.WriteString("\tif r.store != nil {\n\t\treturn r.store\n\t}\n")
	fmt.Fprintf(b, "\ts, _ := %s.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(%s)\n", alias, store)
	b.WriteString("\treturn s\n}\n\n")

	// An entity without local subclasses keeps the direct storage; an Id of
	// a subclass of another package finds its storage through
	// <Entity>StorageI in the registry.
	ifaceName := gone.StorageInterfaceName(name)
	fallback := func(call, zero string) {
		fmt.Fprintf(b, "\tif s, ok := %s.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(%s); ok {\n\t\treturn s.%s\n\t}\n", alias, ifaceName, call)
		fmt.Fprintf(b, "\treturn %s\n}\n\n", zero)
	}

	// Get and Release keep the common case (a ref taken from a value, store
	// cached) on a straight line: the registry lookup and the interface
	// fallback live in separate methods. This keeps one call out of the hot
	// path for every typed-ref Get/Release in a system.
	fmt.Fprintf(b, "func (r %sRef) Get() (%s, bool) {\n", name, name)
	b.WriteString("\tif s := r.store; s != nil {\n")
	if iface {
		fmt.Fprintf(b, "\t\treturn s.As%s(r.Id)\n", name)
	} else {
		b.WriteString("\t\treturn s.load(r.Id)\n")
	}
	b.WriteString("\t}\n\treturn r.getRegistered()\n}\n\n")

	fmt.Fprintf(b, "func (r %sRef) IsValid() bool {\n", name)
	b.WriteString("\t_, ok := r.Get()\n\treturn ok\n}\n\n")
	fmt.Fprintf(b, "func (r %sRef) Defer() %sRef {\n", name, name)
	b.WriteString("\tr.Release()\n")
	fmt.Fprintf(b, "\treturn %sRef{}\n}\n\n", name)

	fmt.Fprintf(b, "func (r %sRef) getRegistered() (%s, bool) {\n", name, name)
	if iface {
		b.WriteString("\ts := r.ecsStore()\n")
		b.WriteString("\tif s == nil {\n\t\treturn " + name + "{}, false\n\t}\n")
		fmt.Fprintf(b, "\treturn s.As%s(r.Id)\n}\n\n", name)
	} else {
		b.WriteString("\ts := r.ecsStore()\n")
		b.WriteString("\tif s != nil {\n\t\treturn s.load(r.Id)\n\t}\n")
		fallback("As"+name+"(r.Id)", name+"{}, false")
	}

	fmt.Fprintf(b, "func (r %sRef) Release() bool {\n", name)
	b.WriteString("\tif s := r.store; s != nil {\n")
	if iface {
		b.WriteString("\t\treturn s.ReleaseId(r.Id)\n")
	} else {
		b.WriteString("\t\treturn s.release(r.Id)\n")
	}
	b.WriteString("\t}\n\treturn r.releaseRegistered()\n}\n\n")

	fmt.Fprintf(b, "func (r %sRef) releaseRegistered() bool {\n", name)
	if iface {
		b.WriteString("\ts := r.ecsStore()\n")
		b.WriteString("\tif s == nil {\n\t\treturn false\n\t}\n")
		b.WriteString("\treturn s.ReleaseId(r.Id)\n}\n\n")
	} else {
		b.WriteString("\ts := r.ecsStore()\n")
		b.WriteString("\tif s != nil {\n\t\treturn s.release(r.Id)\n\t}\n")
		fallback("ReleaseId(r.Id)", "false")
	}

	// Upcasts keep the Id; a cached store converts, a nil one stays nil
	// (a nil *Storage in an interface would not compare equal to nil).
	// The ref of an imported base has an unexported store: only the Id.
	for _, a := range em.chain {
		base := a.meta.name
		fmt.Fprintf(b, "func (r %sRef) %sRef() %sRef {\n", name, base, a.meta.typeName())
		if a.meta.imported {
			fmt.Fprintf(b, "\treturn %sRef{Id: r.Id}\n}\n\n", a.meta.typeName())
			continue
		}
		fmt.Fprintf(b, "\tout := %sRef{Id: r.Id}\n", base)
		b.WriteString("\tif r.store != nil {\n\t\tout.store = r.store\n\t}\n")
		b.WriteString("\treturn out\n}\n\n")
	}

	// ecs.Entity[T]: the generic ecs.Ref[T] reaches the entity through
	// these, by Id alone (D40). They are methods of the entity value, not
	// of the ref, so ecs.Ref[T] can require them of T at compile time.
	fmt.Fprintf(b, "func (%s) EcsLoad(id %s.Id) (%s, bool) {\n", name, alias, name)
	fmt.Fprintf(b, "\treturn %sRef{Id: id}.Get()\n}\n\n", name)
	fmt.Fprintf(b, "func (%s) EcsRelease(id %s.Id) bool {\n", name, alias)
	fmt.Fprintf(b, "\treturn %sRef{Id: id}.Release()\n}\n\n", name)
	// Every storage of this entity or of one derived from it implements
	// the storage interface (As<Entity>, ReleaseId); Ref[T].IsValid checks
	// with it that an id names a T before it checks the generation.
	fmt.Fprintf(b, "func (%s) EcsHeldBy(s any) bool {\n", name)
	fmt.Fprintf(b, "\t_, ok := s.(%s)\n\treturn ok\n}\n\n", gone.StorageInterfaceName(name))

	// Downcast: an Id of this concrete type, from a ref of any base.
	if len(em.chain) > 0 && !em.abstract {
		fmt.Fprintf(b, "func %sRefOf(id %s.Id) (%sRef, bool) {\n", name, alias, name)
		fmt.Fprintf(b, "\tif id.IsNull() || id.GetType() != _%sType.Id {\n\t\treturn %sRef{}, false\n\t}\n", name, name)
		fmt.Fprintf(b, "\treturn %sRef{Id: id}, true\n}\n\n", name)
	}
}

// renderAbstract writes what an abstract entity has: no storage, only the
// storage interface and the typed ref used to reach its subclasses.
func renderAbstract(em *entityMeta, alias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	line(em.spec.Pos(), &b)
	renderStorageInterface(&b, em, alias)
	renderRef(&b, em, alias)
	return b.String()
}
