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
	"cmd/internal/objabi"
)

// packageMeta is the per-package build-time description used by the global
// query phase. It contains no runtime state; it is a source-tree artifact.
type packageMeta struct {
	Package     string       `json:"package"`
	PackageName string       `json:"package_name"`
	Entities    []metaEntity `json:"entities"`
	Queries     []metaQuery  `json:"queries"`
	Worlds      []metaWorld  `json:"worlds"`
}

type metaEntity struct {
	Name       string          `json:"name"`
	LocalName  string          `json:"local"`
	Storage    string          `json:"storage"`
	Components []metaComponent `json:"components"`
}

type metaComponent struct {
	Field  string      `json:"field"`
	Key    string      `json:"key"`
	Type   string      `json:"type"`
	Flags  uint32      `json:"flags,omitempty"`
	Supers []metaSuper `json:"supers,omitempty"`
}

// metaSuper is a component embedded in a column's component (D35): a query
// for it takes &e.Field + Path.
type metaSuper struct {
	Key  string `json:"key"`
	Path string `json:"path"`
}

type metaQuery struct {
	Name    string      `json:"name"`
	Package string      `json:"package"`
	Fields  []metaField `json:"fields"`
}

type metaField struct {
	Name  string `json:"name"`
	Key   string `json:"key"`
	Type  string `json:"type"`
	Flags uint32 `json:"flags,omitempty"`

	// Optional and Group are ecs:"optional" and the name of its group, for
	// querygen, which matches queries as matchQuery does (R48).
	Optional bool   `json:"optional,omitempty"`
	Group    string `json:"group,omitempty"`
}

type metaWorld struct {
	Name     string            `json:"name"`
	Entities []metaWorldEntity `json:"entities"`
}

type metaWorldEntity struct {
	Field       string `json:"field"`
	Name        string `json:"name"`
	Package     string `json:"package,omitempty"`
	StoragePkg  string `json:"storage_pkg"`
	StorageName string `json:"storage_name"`
}

func canonicalMetaKey(pkg, key string) string {
	if strings.Contains(key, ".") {
		return key
	}
	if pkg == "" {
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

func writePackageMeta(ctx *gone.Context, first *gone.Spec, entities []*entityMeta, queries []*queryMeta, worlds []*gone.Spec, supers map[string][]superRef) {
	if first == nil || first.File == nil {
		return
	}
	dir := stateDir(ctx, first.File)
	if dir == "" {
		return
	}
	pkg := ctx.PkgPath
	if pkg == "" {
		pkg = packageName(first)
	}
	m := packageMeta{Package: pkg, PackageName: packageName(first)}
	for _, em := range entities {
		if em.abstract {
			continue // no storage, nothing to query (D35)
		}
		me := metaEntity{
			Name:      typeFullName(ctx, em.spec),
			LocalName: em.name,
			Storage:   gone.StorageTypeName(em.name),
		}
		for _, f := range em.fields {
			if !f.component || f.abstract {
				continue
			}
			mc := metaComponent{
				Field: f.name,
				Key:   canonicalMetaKey(pkg, f.key),
				Type:  fieldTypeString(f.expr, f.pointer),
				Flags: f.flags,
			}
			for _, r := range supers[f.key] {
				mc.Supers = append(mc.Supers, metaSuper{Key: canonicalMetaKey(pkg, r.key), Path: r.path})
			}
			me.Components = append(me.Components, mc)
		}
		m.Entities = append(m.Entities, me)
	}
	for _, qm := range queries {
		mq := metaQuery{Name: qm.spec.Name(), Package: pkg}
		for _, f := range qm.fields {
			mq.Fields = append(mq.Fields, metaField{
				Name:  f.name,
				Key:   canonicalMetaKey(pkg, f.key),
				Type:  fieldTypeString(f.expr, f.pointer),
				Flags: f.flags,

				Optional: f.flags&flagOptional != 0,
				Group:    f.optionalGroup,
			})
		}
		m.Queries = append(m.Queries, mq)
	}
	for _, ws := range worlds {
		mw := metaWorld{Name: ws.Name()}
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
			mw.Entities = append(mw.Entities, metaWorldEntity{
				Field:       field,
				Name:        we.Name,
				Package:     fullPkg,
				StoragePkg:  we.Pkg,
				StorageName: gone.StorageTypeName(we.Name),
			})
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
