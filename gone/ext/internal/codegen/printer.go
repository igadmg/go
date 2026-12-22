// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package codegen has what the generators of this module share: the registry
// of generated names, the imports of a generated file, struct tags, and what
// GONE lowering makes of an entity.
package codegen

import (
	"fmt"
	"go/types"
	"slices"
	"strings"

	"gone.ext/sdk"
)

// Printer writes names and types into one generated file of a package and
// collects the imports they need. It marks the names as package-level ones
// (sdk.OuterPrefix), so a parameter or a local of the same name does not hide
// them.
type Printer struct {
	Names *Names // of the package and of the file's imports

	pkg     *types.Package
	imports map[string]string // import path -> name in the file
}

func NewPrinter(pkg *types.Package) *Printer {
	return &Printer{Names: PackageNames(pkg), pkg: pkg, imports: map[string]string{}}
}

// Pkg returns the package of the file.
func (p *Printer) Pkg() *types.Package { return p.pkg }

// Qualify returns the name of package q in the file, importing it, or "" for
// the package of the file.
func (p *Printer) Qualify(q *types.Package) string {
	if q == nil || q == p.pkg {
		return ""
	}
	name, ok := p.imports[q.Path()]
	if !ok {
		name = p.Names.Fresh("", q.Name(), "x")
		p.imports[q.Path()] = name
	}
	return sdk.OuterPrefix + name
}

// Name returns the declaration name of package q as the file calls it.
func (p *Printer) Name(q *types.Package, name string) string {
	if s := p.Qualify(q); s != "" {
		return s + "." + name
	}
	return sdk.OuterPrefix + name
}

// TypeString returns t as the file writes it.
func (p *Printer) TypeString(t types.Type) string {
	const own = "\x00" // stands for the package of the file
	s := types.TypeString(t, func(q *types.Package) string {
		if q := p.Qualify(q); q != "" {
			return q
		}
		return own
	})
	return strings.ReplaceAll(s, own+".", sdk.OuterPrefix)
}

// WriteImports writes the import declaration of the file.
func (p *Printer) WriteImports(b *strings.Builder) {
	if len(p.imports) == 0 {
		return
	}
	var paths []string
	for path := range p.imports {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	b.WriteString("import (\n")
	for _, path := range paths {
		fmt.Fprintf(b, "\t%s %q\n", p.imports[path], path)
	}
	b.WriteString(")\n\n")
}
