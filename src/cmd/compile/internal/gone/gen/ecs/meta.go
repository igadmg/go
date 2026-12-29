// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/internal/gonemeta"
	"cmd/internal/objabi"
)

// canonicalMetaKey returns the full name of the component key of package pkg.
func canonicalMetaKey(pkg, key string) string {
	if imported(key) || pkg == "" {
		return key
	}
	return pkg + "." + key
}

// stateDir returns the directory of the package's state files: the
// package directory cmd/go passes (-gone-pkgdir), or else that of file.
func stateDir(ctx *gone.Context, file *syntax.File) string {
	if ctx != nil && ctx.PkgDir != "" {
		return ctx.PkgDir
	}
	return metaDir(file)
}

func metaDir(file *syntax.File) string {
	if file == nil {
		return ""
	}
	if file.Pos().Base() == nil {
		return ""
	}
	name := file.Pos().FileBase().Filename()
	if name == "" {
		return ""
	}
	if !filepath.IsAbs(name) {
		cwd, err := os.Getwd()
		if err != nil {
			return ""
		}
		name = filepath.Join(cwd, name)
	}
	return filepath.Dir(name)
}

func (p *pkgState) writePackageMeta() {
	first := p.firstSpec
	if first == nil || first.File == nil {
		return
	}
	dir := stateDir(p.ctx, first.File)
	if dir == "" {
		return
	}
	m := gonemeta.Package{Package: p.pkg, PackageName: packageName(first)}
	for _, em := range p.entities {
		if !em.abstract { // no storage, nothing to query (D35)
			m.Entities = append(m.Entities, p.metaOfEntity(em))
		}
	}
	for _, qm := range p.queries {
		m.Queries = append(m.Queries, metaOfQuery(p.pkg, qm))
	}
	for _, ws := range p.worldSpecs {
		mw := gonemeta.World{Name: ws.Name()}
		for _, we := range ws.WorldEntities {
			field := we.Field
			if field == "" {
				field = we.Name
			}
			fullPkg := we.Pkg
			if fullPkg != "" && ws.File != nil {
				if k := importKey(ws.File, fullPkg, we.Name); strings.Contains(k, ".") {
					fullPkg = k[:strings.LastIndexByte(k, '.')]
				}
			}
			mw.Entities = append(mw.Entities, gonemeta.WorldEntity{Field: field, Name: we.Name, Package: fullPkg})
		}
		m.Worlds = append(m.Worlds, mw)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	writeFileAtomic(filepath.Join(dir, objabi.GoneMetaFile), data)
}

// metaOfEntity describes the entity em.
func (p *pkgState) metaOfEntity(em *entityMeta) gonemeta.Entity {
	me := gonemeta.Entity{Name: p.pkg + "." + em.name, LocalName: em.name, Storage: gone.StorageTypeName(em.name)}
	for _, f := range em.fields {
		if f.abstract {
			continue
		}
		mc := gonemeta.Component{
			Field: f.name,
			Key:   canonicalMetaKey(p.pkg, f.key),
			Type:  fieldTypeString(f.expr, f.fill == nil),
			Flags: f.flags,
			Value: f.fill != nil,
		}
		for _, r := range p.comps.supersOf(f.key) {
			mc.Supers = append(mc.Supers, gonemeta.Super{Key: canonicalMetaKey(p.pkg, r.key), Path: r.path, Several: r.several})
		}
		me.Components = append(me.Components, mc)
	}
	return me
}

// metaOfQuery describes the query qm of package pkg.
func metaOfQuery(pkg string, qm *queryMeta) gonemeta.Query {
	mq := gonemeta.Query{Name: qm.spec.Name(), Package: pkg}
	for _, f := range qm.fields {
		mq.Fields = append(mq.Fields, gonemeta.Field{
			Name:  f.name,
			Key:   canonicalMetaKey(pkg, f.key),
			Type:  f.typ(),
			Flags: f.flags,

			Optional: f.flags&flagOptional != 0,
			Group:    f.optionalGroup,
			Absent:   f.flags&flagAbsent != 0,
			Value:    f.value,
		})
	}
	return mq
}

// writeFileAtomic replaces name with data unless it already holds exactly
// data. Concurrent compiles of one package (p and p [p.test]) may write the
// same file at once: a rename keeps readers from ever seeing a torn file.
// Errors are ignored, as before: the file is a build artifact, and a
// read-only source tree must not fail the build.
func writeFileAtomic(name string, data []byte) {
	if old, err := os.ReadFile(name); err == nil && string(old) == string(data) {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".*.tmp")
	if err != nil {
		return
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, name); err != nil {
		os.Remove(tmp)
	}
}
