// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
)

// emitDtos emits the DTOs of the local components.
func (p *pkgState) emitDtos() error {
	// DTOs of the local components (D39): what a save writes of them.
	p.dtos = localDtos(p.ctx.Files, p.structDecl, p.structFile, p.ext, p.sink)
	dtoOutputs, err := generateDtos(p.dtos, p.structDecl, p.structFile)
	if err != nil {
		return err
	}
	p.outputs = append(p.outputs, dtoOutputs...)

	return nil
}

// emitWorldSaves emits the Save and Load of every world.
func (p *pkgState) emitWorldSaves() error {
	ctx, ext, events := p.ctx, p.ext, p.events
	for _, spec := range p.worldSpecs {
		if spec.File == nil {
			continue
		}
		alias, ok := gone.CodeAlias(spec.File, runtimePath, runtimeName)
		if !ok {
			continue
		}
		fields := make([]worldSaveField, 0, len(spec.WorldEntities))
		seen := map[string]bool{}
		for _, we := range spec.WorldEntities {
			field := we.Field
			if field == "" {
				field = we.Name
			}
			if seen[field] {
				continue
			}
			seen[field] = true
			event := events[we.Name]
			typeName := ""
			if we.Pkg != "" {
				key := importKey(spec.File, we.Pkg, we.Name)
				event = ext.isEvent(key)
				typeName = key
			} else {
				pkg := ctx.PkgPath
				if pkg == "" {
					pkg = packageName(spec)
				}
				typeName = pkg + "." + we.Name
			}
			fields = append(fields, worldSaveField{field: field, typeName: typeName, event: event})
		}
		decls, err := gone.ParseGenerated(renderWorldSave(spec, fields, alias))
		if err != nil {
			return fmt.Errorf("ecs: generated world save for %s: %w", spec.Name(), err)
		}
		p.outputs = append(p.outputs, gone.Output{File: spec.File, Decls: decls})
	}

	return nil
}

type worldSaveField struct {
	field    string
	typeName string // full type name of the storage, as SaveStorage.Name
	event    bool   // an event queue: no world id, not saved
}

func renderWorldSave(spec *gone.Spec, fields []worldSaveField, alias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	gone.Line(&b, spec.Pos())
	fmt.Fprintf(&b, "var _%sId %s.WorldT\n\n", spec.Name(), alias)

	fmt.Fprintf(&b, "func New%s() *%s {\n", spec.Name(), spec.Name())
	fmt.Fprintf(&b, "\tw := &%s{}\n", spec.Name())
	// One live instance per world id (D48): claim it before binding the
	// storages, so a second New panics without overwriting the registry.
	fmt.Fprintf(&b, "\t%s.ClaimWorld(_%sId, w)\n", alias, spec.Name())
	// Event queues have no world id and are not saved: only Destroy
	// resets them.
	var events []worldSaveField
	storages := fields[:0:0]
	for _, f := range fields {
		if f.event {
			events = append(events, f)
		} else {
			storages = append(storages, f)
		}
	}
	fields = storages
	// The world has the storages it declares and no other (D65): an entity
	// of a type it does not declare cannot live in it. Storages are
	// registered here, once, never on the Make path.
	for _, f := range fields {
		fmt.Fprintf(&b, "\tw.%s.SetWorld(_%sId)\n", f.field, spec.Name())
	}
	b.WriteString("\treturn w\n}\n\n")

	name := spec.Name()
	fmt.Fprintf(&b, "func (w *%s) Destroy() {\n", name)
	fmt.Fprintf(&b, "\tif !%s.ReleaseWorld(_%sId, w) {\n\t\treturn\n\t}\n", alias, name)
	for _, f := range fields {
		fmt.Fprintf(&b, "\tw.%s.Reset()\n", f.field)
		fmt.Fprintf(&b, "\t%s.UnregisterStorage(_%sId, w.%s.TypeId(), &w.%s)\n", alias, name, f.field, f.field)
	}
	for _, f := range events {
		fmt.Fprintf(&b, "\tw.%s.Reset()\n", f.field)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (w *%s) EcsWorldId() %s.WorldT {\n\treturn _%sId\n}\n\n", name, alias, name)

	fmt.Fprintf(&b, "func (w *%s) EcsStorages() []%s.SaveStorage {\n", name, alias)
	b.WriteString("\treturn []" + alias + ".SaveStorage{\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\tw.%s.EcsSaveStorage(),\n", f.field)
	}
	b.WriteString("\t}\n}\n\n")

	// EcsRemapEvents rewrites the ids in the queued events (PackWorlds,
	// D60); the storages are rewritten through the registry.
	fmt.Fprintf(&b, "func (w *%s) EcsRemapEvents(fn func(%s.Id) %s.Id) {\n", name, alias, alias)
	for _, f := range events {
		fmt.Fprintf(&b, "\tw.%s.EcsRemapIds(fn)\n", f.field)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (w *%s) EcsSave(enc %s.Encoder, filter *%s.SaveFilter) error {\n", name, alias, alias)
	for _, f := range fields {
		fmt.Fprintf(&b, "\tif err := w.%s.SaveFiltered(enc, filter); err != nil {\n\t\treturn err\n\t}\n", f.field)
	}
	b.WriteString("\treturn nil\n}\n\n")

	// EcsLoadNamed reads the storage sections named in the save. A storage added
	// to the world after the save has no section and is reset; a saved
	// storage missing from the world is skipped if its type was declared
	// removed (ecs.RegisterRemovedStorage, R5), else the save is invalid
	// (DF4). Nothing is
	// changed before the returned function is called (DF6).
	fmt.Fprintf(&b, "func (w *%s) EcsLoadNamed(dec %s.Decoder, remap *%s.IdRemap, saved []%s.SaveStorage) (func(), error) {\n", name, alias, alias, alias)
	b.WriteString("\tseen := map[string]bool{}\n")
	b.WriteString("\tvar commits []func()\n")
	b.WriteString("\tfor _, st := range saved {\n")
	b.WriteString("\t\tif seen[st.Name] {\n\t\t\treturn nil, " + alias + ".ErrInvalidSave\n\t\t}\n")
	b.WriteString("\t\tseen[st.Name] = true\n")
	b.WriteString("\t\tswitch st.Name {\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\tcase %q:\n", f.typeName)
		fmt.Fprintf(&b, "\t\t\tcommit, err := w.%s.EcsLoadPrepareNamed(dec, remap, st)\n", f.field)
		b.WriteString("\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n")
		b.WriteString("\t\t\tcommits = append(commits, commit)\n")
	}
	// Any other name is a storage the world does not declare: skipped when
	// its type was declared removed, an invalid save otherwise (R5).
	b.WriteString("\t\tdefault:\n")
	fmt.Fprintf(&b, "\t\t\tif err := %s.SkipStorage(dec, _%sId, st); err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n", alias, name)
	b.WriteString("\t\t}\n\t}\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\tif !seen[%q] {\n\t\tcommits = append(commits, func() { w.%s.Reset() })\n\t}\n", f.typeName, f.field)
	}
	b.WriteString("\treturn func() {\n\t\tfor _, commit := range commits {\n\t\t\tcommit()\n\t\t}\n\t}, nil\n}\n\n")

	// Save and Load of one world are ecs.Save/ecs.Load with just this world:
	// every other world is temporary for that save.
	fmt.Fprintf(&b, "func (w *%s) Save(enc %s.Encoder) error {\n\treturn %s.Save(enc, w)\n}\n\n", name, alias, alias)
	fmt.Fprintf(&b, "func (w *%s) Load(dec %s.Decoder) error {\n\treturn %s.Load(dec, w)\n}\n\n", name, alias, alias)
	return b.String()
}
