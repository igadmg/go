// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package querygen is the global GONE query phase.
//
// It reads the ECS meta files of a module and generates world query methods
// and query sources for queries declared in other packages. The compiler
// generates the plain queries of a package itself.
package querygen

import (
	"encoding/json"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"cmd/internal/gonemeta"
	"cmd/internal/objabi"
)

// FileName is the file generated for a package.
const FileName = "zz_gone_queries.go"

// Run generates the query methods of every package of the module at root.
// The files are written below out, mirroring the package directories: the
// driver keeps them in its cache and passes them to go build through an
// overlay. It returns what to tell the user about queries it left out.
func Run(root, out string) (warnings []string, err error) {
	mod, err := scanModule(root)
	if err != nil {
		return nil, err
	}
	if err := mod.generate(root, out); err != nil {
		return nil, err
	}
	return mod.warnings, nil
}

func (mod *module) generate(root, out string) error {
	files := mod.files

	entities := map[string]gonemeta.Entity{}
	for _, f := range files {
		for _, e := range f.Entities {
			entities[e.Name] = e
		}
	}

	byDir := map[string]*gonemeta.Package{}
	for _, f := range files {
		byDir[f.Dir] = f
	}

	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	// By package path, on every system alike: of two packages that would
	// import each other for their queries the first one does (mod.use).
	sort.Slice(dirs, func(i, j int) bool { return byDir[dirs[i]].Package < byDir[dirs[j]].Package })

	for _, dir := range dirs {
		f := byDir[dir]
		var file strings.Builder
		fmt.Fprintf(&file, "package %s\n\n", f.PackageName)
		imports := map[string]string{}
		var body strings.Builder
		for _, w := range f.Worlds {
			// Names a generated method must not take: the world's fields,
			// its generated methods, and methods emitted earlier.
			taken := worldMethods(f.Dir, w.Name)
			for _, we := range w.Entities {
				taken[we.Field] = "world field"
			}
			for _, q := range allQueries(files) {
				if !mod.visible(q, f) {
					continue
				}
				type use struct {
					field string
					row   gonemeta.Row
				}
				var uses []use
				for _, we := range w.Entities {
					full := we.Package
					if full == "" {
						full = f.Package + "." + we.Name
					} else {
						full = full + "." + we.Name
					}
					ent, ok := entities[full]
					if !ok {
						continue
					}
					row, ok, problem := gonemeta.Match(ent, q, f.Package)
					if problem != nil {
						mod.warnf("%s: skipping query %s.%s for %s: %v", f.Dir, q.Package, q.Name, full, problem)
					}
					if ok {
						uses = append(uses, use{field: we.Field, row: row})
					}
				}
				if len(uses) == 0 {
					continue
				}
				if what, ok := taken[q.Name]; ok {
					mod.warnf("%s: skipping query %s.%s: world %s already has a %s named %s", dir, q.Package, q.Name, w.Name, what, q.Name)
					continue
				}
				if why := mod.use(q, f); why != "" {
					mod.warnf("%s: skipping query %s.%s: %s", f.Dir, q.Package, q.Name, why)
					continue
				}
				taken[q.Name] = "query method"
				alias := ""
				if q.Package != f.Package {
					var ok bool
					alias, ok = imports[q.Package]
					if !ok {
						alias = "q" + strconv.Itoa(len(imports))
						imports[q.Package] = alias
					}
				}
				qname := q.Name
				if alias != "" {
					qname = alias + "." + q.Name
				}
				fmt.Fprintf(&body, "func (w *%s) %s() ecs.Seq[%s] {\n", w.Name, q.Name, qname)
				fmt.Fprintf(&body, "\treturn func(yield func(%s) bool) {\n", qname)
				for _, u := range uses {
					fmt.Fprintf(&body, "\t\tfor e := range w.%s.Enum() {\n", u.field)
					u.row.Write(&body, "\t\t\t", q, qname, "ecs")
					body.WriteString("\t\t}\n")
				}
				body.WriteString("\t}\n}\n\n")
			}
		}
		generateRegistrations(&body, imports, f, mod)

		if body.Len() == 0 {
			continue
		}
		// Imports are written before the body; use aliases in sorted order.
		imports["ecs"] = ""
		keys := make([]string, 0, len(imports))
		for path := range imports {
			keys = append(keys, path)
		}
		sort.Strings(keys)
		file.WriteString("import (\n")
		for _, path := range keys {
			if alias := imports[path]; alias != "" {
				fmt.Fprintf(&file, "\t%s %q\n", alias, path)
			} else {
				fmt.Fprintf(&file, "\t%q\n", path)
			}
		}
		file.WriteString(")\n\n")
		file.WriteString(body.String())

		src, err := format.Source([]byte(file.String()))
		if err != nil {
			return fmt.Errorf("%s: %v\n%s", dir, err, file.String())
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		writeDir := filepath.Join(out, rel)
		if err := os.MkdirAll(writeDir, 0o777); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(writeDir, FileName), src, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// generateRegistrations writes the query sources of a package that owns
// entities. The query it satisfies may be declared in a package it cannot be
// seen from (the query owner cannot import the storage owner): gfx draws
// through ecs.QuerySeq[gfx.DrawQuery] and cannot name the storages of a game.
// The package registers its own sources in the global query phase, and the
// generated init hands RegisterQueries to ecs, so the program runs them all
// with one call.
//
// A package that declares worlds registers them too (D88): its world query
// methods serve code that holds the world, the sources serve a query owner
// that walks ecs.QuerySeq. Without them the entities of such a package were
// invisible to the query owner: mengine drew none of the draw calls of a
// game whose entities have their own storages.
//
// An entity of a package that the one of the query imports cannot be registered
// by its owner, so the package of the query does it (D135).
//
// RegisterQueries also names the entities of the package: ecs.Rows tells by them
// a program built without this phase from one that has no rows.
func generateRegistrations(body *strings.Builder, imports map[string]string, f *gonemeta.Package, mod *module) {
	type source struct {
		name      string
		rowName   string
		qname     string
		alias     string
		pkgPath   string
		entity    gonemeta.Entity
		owner     string // the alias of the package of an imported entity
		ownerPath string
		query     gonemeta.Query
		row       gonemeta.Row
	}

	before := map[string]bool{} // the imports of the world query methods
	for path := range imports {
		before[path] = true
	}

	var sources []source
	for _, q := range allQueries(mod.files) {
		alias := ""
		if !mod.visible(q, f) {
			continue
		}
		if q.Package != f.Package {
			var ok bool
			alias, ok = imports[q.Package]
			if !ok {
				alias = "q" + strconv.Itoa(len(imports))
				imports[q.Package] = alias
			}
		}
		qname := q.Name
		if alias != "" {
			qname = alias + "." + q.Name
		}

		for _, ent := range f.Entities {
			row, ok, problem := gonemeta.Match(ent, q, f.Package)
			if problem != nil {
				mod.warnf("%s: skipping query %s.%s for %s: %v", f.Dir, q.Package, q.Name, ent.Name, problem)
			}
			if !ok {
				continue
			}
			if why := mod.use(q, f); why != "" {
				mod.warnf("%s: skipping query %s.%s: %s", f.Dir, q.Package, q.Name, why)
				continue
			}
			sources = append(sources, source{
				name:    querySourceName("querySource_", ent, q, alias),
				rowName: querySourceName("queryRow_", ent, q, alias),
				qname:   qname,
				alias:   alias,
				pkgPath: q.Package,
				entity:  ent,
				query:   q,
				row:     row,
			})
		}
	}

	for _, owner := range mod.files {
		if !mod.reaches(f, owner) {
			continue
		}
		for _, q := range f.Queries {
			for _, ent := range owner.Entities {
				if !token.IsExported(ent.LocalName) {
					continue
				}
				row, ok, problem := gonemeta.Match(ent, q, f.Package)
				if problem != nil {
					mod.warnf("%s: skipping query %s.%s for %s: %v", f.Dir, q.Package, q.Name, ent.Name, problem)
				}
				if !ok {
					continue
				}
				alias, ok := imports[owner.Package]
				if !ok {
					alias = "q" + strconv.Itoa(len(imports))
					imports[owner.Package] = alias
				}
				sources = append(sources, source{
					name:      querySourceName("querySource_"+alias+"_", ent, q, ""),
					rowName:   querySourceName("queryRow_"+alias+"_", ent, q, ""),
					qname:     q.Name,
					entity:    ent,
					owner:     alias,
					ownerPath: owner.Package,
					query:     q,
					row:       row,
				})
			}
		}
	}

	if len(sources) == 0 && len(f.Entities) == 0 {
		return
	}

	// Only the packages a source actually names are imported: a query that
	// matched no entity must not leave an unused import behind. The world
	// query methods written before keep theirs.
	for path := range imports {
		if !before[path] {
			delete(imports, path)
		}
	}
	for _, s := range sources {
		if s.alias != "" {
			imports[s.pkgPath] = s.alias
		}
		if s.owner != "" {
			imports[s.ownerPath] = s.owner
		}
	}
	imports["ecs"] = ""

	for _, s := range sources {
		owner := ""
		if s.owner != "" {
			owner = s.owner + "."
		}
		fmt.Fprintf(body, "func %s(w ecs.WorldT, part ecs.Part, yield func(%s) bool) {\n", s.name, s.qname)
		fmt.Fprintf(body, "\ts, ok := ecs.StorageFor(w, %s%s_Type.Id).(*%s%s)\n", owner, s.entity.LocalName, owner, s.entity.Storage)
		body.WriteString("\tif !ok {\n\t\treturn\n\t}\n\n")
		body.WriteString("\tfor e := range s.EnumPart(part) {\n")

		s.row.Write(body, "\t\t", s.query, s.qname, "ecs")
		body.WriteString("\t}\n}\n\n")

		// The row of one entity, for ecs.Rows.At (D118).
		fmt.Fprintf(body, "func %s(w ecs.WorldT, id ecs.Id) (row %s, ok bool) {\n", s.rowName, s.qname)
		if owner == "" {
			fmt.Fprintf(body, "\ts, found := ecs.StorageFor(w, %s_Type.Id).(*%s)\n", s.entity.LocalName, s.entity.Storage)
			body.WriteString("\tif !found {\n\t\treturn\n\t}\n")
			body.WriteString("\te, found := s.load(id)\n\tif !found {\n\t\treturn\n\t}\n")
		} else { // load is not exported; the id says the world
			fmt.Fprintf(body, "\te, found := %s%s{}.EcsLoad(id)\n\tif !found {\n\t\treturn\n\t}\n", owner, s.entity.LocalName)
		}
		fmt.Fprintf(body, "\tyield := func(q %s) bool {\n\t\trow, ok = q, true\n\t\treturn false\n\t}\n", s.qname)
		s.row.Write(body, "\t", s.query, s.qname, "ecs")
		body.WriteString("\treturn\n}\n\n")
	}

	body.WriteString("// RegisterQueries registers every query source of this package. The global\n")
	body.WriteString("// query phase runs it once, after the main world is installed.\n")
	body.WriteString("func RegisterQueries() bool {\n\tregistered := false\n")
	for _, ent := range f.Entities {
		fmt.Fprintf(body, "\tecs.RegisterQueryEntity(%s_Type.Id)\n", ent.LocalName)
	}
	for _, s := range sources {
		typ := s.entity.LocalName + "_Type.Id"
		if s.owner != "" {
			typ = s.owner + "." + typ
		}
		fmt.Fprintf(body, "\tif ecs.RegisterQueryPart(%s, %s) {\n\t\tregistered = true\n\t}\n", typ, s.name)
		fmt.Fprintf(body, "\tecs.RegisterQueryRow(%s, %s)\n", typ, s.rowName)
	}
	body.WriteString("\n\treturn registered\n}\n\n")
	body.WriteString("func init() {\n\tecs.RegisterQueryPackage(RegisterQueries)\n}\n")
}

// querySourceName is the generated function name of one entity/query pair,
// after prefix.
// The package alias keeps two queries of the same name apart.
func querySourceName(prefix string, ent gonemeta.Entity, q gonemeta.Query, alias string) string {
	pkg := "local"
	if alias != "" {
		pkg = alias
	}

	return prefix + ident(ent.LocalName) + "_" + ident(pkg) + "_" + ident(q.Name)
}

// ident keeps an identifier importable: generated names only.
func ident(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}

	return b.String()
}

// separateMain gives a main package an identity of its own. cmd/go compiles
// every main package with the path "main", so the metadata of all programs
// of a module says package "main" and names their types main.T; read as is,
// the entities, components and queries of one program would be taken for
// those of another, and its world would get methods for queries it does not
// have. The package becomes "main@<dir>", and so do the "main." prefixes of
// its names and keys. Nothing outside a main package can refer to it, so no
// other metadata names "main".
func separateMain(m *gonemeta.Package) {
	if m.Package != "main" {
		return
	}
	id := "main@" + filepath.ToSlash(m.Dir)
	fix := func(s string) string {
		if s == "main" {
			return id
		}
		if rest, ok := strings.CutPrefix(s, "main."); ok {
			return id + "." + rest
		}
		return s
	}
	m.Package = id
	for i := range m.Entities {
		e := &m.Entities[i]
		e.Name = fix(e.Name)
		for j := range e.Components {
			c := &e.Components[j]
			c.Key = fix(c.Key)
			for k := range c.Supers {
				c.Supers[k].Key = fix(c.Supers[k].Key)
			}
		}
	}
	for i := range m.Queries {
		q := &m.Queries[i]
		q.Package = fix(q.Package)
		for j := range q.Fields {
			q.Fields[j].Key = fix(q.Fields[j].Key)
		}
	}
	for i := range m.Worlds {
		for j := range m.Worlds[i].Entities {
			we := &m.Worlds[i].Entities[j]
			we.Package = fix(we.Package)
		}
	}
}

func allQueries(files []*gonemeta.Package) []gonemeta.Query {
	var qs []gonemeta.Query
	for _, f := range files {
		qs = append(qs, f.Queries...)
	}
	return qs
}

// PackageImports returns the import paths of the package in dir, from the
// import clauses of its Go files, without tests and the file of this tool.
func PackageImports(dir string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		// .gone files have a plain Go package clause and imports, so
		// ImportsOnly parses them too.
		if e.IsDir() || !isSource(name) {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ImportsOnly)
		if err != nil {
			continue
		}
		for _, imp := range f.Imports {
			if path, err := strconv.Unquote(imp.Path.Value); err == nil {
				out[path] = true
			}
		}
	}
	return out
}

// module is the module under the root of a run: the metadata of its
// packages, and what every one of them imports.
type module struct {
	files   []*gonemeta.Package
	names   map[string]string          // package path -> name
	paths   map[string]string          // meta.Package -> import path; they differ for a main package
	imports map[string]map[string]bool // of every package, from its sources
	added   map[string]map[string]bool // by the files of this run

	warnings []string
}

// warnf reports a query that is left out, once: world methods and query
// sources leave it out for the same reasons.
func (m *module) warnf(format string, args ...any) {
	if msg := fmt.Sprintf(format, args...); !slices.Contains(m.warnings, msg) {
		m.warnings = append(m.warnings, msg)
	}
}

// goneDecl finds the names declared with an ECS keyword.
var goneDecl = regexp.MustCompile(`(?m)^[ \t]*(?:type[ \t]+)?[\pL_][\pL\pN_]*[ \t]+(?:entity|query|world)\b`)

// scanModule reads the module at root. A directory with a go.mod of its own
// is another module, which the packages of this one do not see (R68).
func scanModule(root string) (*module, error) {
	m := &module{
		names:   map[string]string{},
		paths:   map[string]string{},
		imports: map[string]map[string]bool{},
		added:   map[string]map[string]bool{},
	}
	modPath := modulePath(filepath.Join(root, "go.mod"))
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if dir != root {
			if d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return filepath.SkipDir
			}
		}
		pkg := ""
		if rel, err := filepath.Rel(root, dir); err == nil && modPath != "" {
			pkg = path.Join(modPath, filepath.ToSlash(rel))
		}
		imports := PackageImports(dir)
		if pkg != "" && len(imports) > 0 {
			m.imports[pkg] = imports
		}
		name := filepath.Join(dir, objabi.GoneMetaFile)
		data, err := os.ReadFile(name)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		// The compiler writes the file for a package with ECS declarations.
		// Once the last one is gone the file only stays behind (R69).
		if !hasDeclarations(dir) {
			return nil
		}
		f := &gonemeta.Package{}
		if err := json.Unmarshal(data, f); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		f.Dir = dir
		separateMain(f)
		m.files = append(m.files, f)
		m.names[f.Package] = f.PackageName
		m.imports[f.Package] = imports
		m.paths[f.Package] = f.Package
		if pkg != "" {
			m.paths[f.Package] = pkg
		}
		return nil
	})
	return m, err
}

// modulePath returns the path of the module line of a go.mod file, or "".
func modulePath(name string) string {
	data, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(line, "//")
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "module" {
			if p, err := strconv.Unquote(fields[1]); err == nil {
				return p
			}
			return fields[1]
		}
	}
	return ""
}

func hasDeclarations(dir string) bool {
	names, _ := filepath.Glob(filepath.Join(globEscape(dir), "*.gone"))
	for _, name := range names {
		if data, err := os.ReadFile(name); err == nil && goneDecl.Match(data) {
			return true
		}
	}
	return false
}

// globEscape makes the pattern of the directory dir itself.
func globEscape(dir string) string {
	if filepath.Separator == '\\' {
		return strings.ReplaceAll(dir, "[", "[[]")
	}
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "*", "\\*", "?", "\\?").Replace(dir)
}

// visible reports whether code of the package f may name the query q and
// make its rows: a query of another package is exported with all its fields,
// is not in a main package or in the internal directory of another tree, and
// its package does not import f. An absent field is not set.
func (m *module) visible(q gonemeta.Query, f *gonemeta.Package) bool {
	if q.Package == f.Package {
		return true
	}
	if !token.IsExported(q.Name) || m.names[q.Package] == "main" || !internalVisible(q.Package, m.paths[f.Package]) {
		return false
	}
	for _, qf := range q.Fields {
		if !qf.Absent && !token.IsExported(qf.Name) {
			return false
		}
	}
	return !m.dependsOn(q.Package, f.Package, false)
}

// reaches reports whether the package f registers the entities of owner for its
// own queries: f imports owner, directly or not, so owner cannot name them.
func (m *module) reaches(f, owner *gonemeta.Package) bool {
	return f != owner && m.names[owner.Package] != "main" && m.dependsOn(f.Package, owner.Package, false) &&
		internalVisible(owner.Package, m.paths[f.Package])
}

// use records that a generated file of f imports the package of q. It
// returns why that cannot be: an earlier generated file already made the
// package of q depend on f (R66).
func (m *module) use(q gonemeta.Query, f *gonemeta.Package) string {
	if q.Package == f.Package {
		return ""
	}
	if m.dependsOn(q.Package, f.Package, true) {
		return q.Package + " imports this package for its own queries, and packages cannot import each other"
	}
	if m.added[f.Package] == nil {
		m.added[f.Package] = map[string]bool{}
	}
	m.added[f.Package][q.Package] = true
	return ""
}

// dependsOn reports whether package from imports to, directly or through
// other packages of the module; with added, also by the generated files.
func (m *module) dependsOn(from, to string, added bool) bool {
	seen := map[string]bool{}
	var visit func(p string) bool
	visit = func(p string) bool {
		if seen[p] {
			return false
		}
		seen[p] = true
		for dep := range m.imports[p] {
			if dep == to || visit(dep) {
				return true
			}
		}
		if added {
			for dep := range m.added[p] {
				if dep == to || visit(dep) {
					return true
				}
			}
		}
		return false
	}
	return visit(from)
}

// internalVisible applies the rule of internal directories: only code below
// the parent of the last one may import the package.
func internalVisible(pkg, from string) bool {
	elems := strings.Split(pkg, "/")
	for i := len(elems) - 1; i >= 0; i-- {
		if elems[i] == "internal" {
			parent := strings.Join(elems[:i], "/")
			return parent == "" || from == parent || strings.HasPrefix(from, parent+"/")
		}
	}
	return true
}

// worldMethods returns the methods that world has without its queries: the
// generated ones (gen/ecs save.go) and those the package declares (R76). A
// query method with the name of a generated one would replace it: the
// compiler takes the file of this tool for the user's.
func worldMethods(dir, world string) map[string]string {
	taken := map[string]string{}
	for _, name := range []string{"Save", "Load", "Destroy", "EcsWorldId", "EcsStorages", "EcsRemapEvents", "EcsSave", "EcsLoadNamed"} {
		taken[name] = "generated method"
	}
	method := regexp.MustCompile(`(?m)^func[ \t]*\([ \t]*(?:[\pL_][\pL\pN_]*[ \t]+)?\*?[ \t]*` + regexp.QuoteMeta(world) + `[ \t]*\)[ \t]*([\pL_][\pL\pN_]*)`)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !isSource(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		for _, m := range method.FindAllSubmatch(data, -1) {
			taken[string(m[1])] = "method"
		}
	}
	return taken
}

// isSource reports whether name is a Go or GONE file of a package proper.
// Tests and the file this tool writes are left out: the latter may hold an
// import a previous run got wrong.
func isSource(name string) bool {
	return (strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".gone")) && !strings.HasSuffix(name, "_test.go") && name != FileName
}
