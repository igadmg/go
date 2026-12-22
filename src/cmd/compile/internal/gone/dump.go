// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"cmd/compile/internal/syntax"
	"cmd/internal/objabi"
)

// DumpGenerated prints declarations in Go syntax.
//
// This is the backend of -gone-dump-gen's declaration view: the output is
// plain Go and can be inspected, diffed or fed to tooling. The build itself
// never reads it.
func DumpGenerated(w io.Writer, decls []syntax.Decl) error {
	for i, d := range decls {
		if i > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		if _, err := syntax.Fprint(w, d, syntax.LineForm); err != nil {
			return err
		}
	}
	return nil
}

// DumpSchema prints the GONE declarations of a package in a small, stable,
// human-readable form.
//
// It must be called before Lower: it describes what the user asked for, not
// the marker fields added during lowering. The output contains no positions,
// absolute paths or timestamps, so it can be diffed in golden tests.
func DumpSchema(w io.Writer, p *Plan) error {
	if p == nil {
		return nil
	}

	pkg := "?"
	if len(p.Files) > 0 && p.Files[0] != nil && p.Files[0].PkgName != nil {
		pkg = p.Files[0].PkgName.Value
	}
	if _, err := fmt.Fprintf(w, "# package %s\n", pkg); err != nil {
		return err
	}

	for _, s := range p.Specs {
		if s == nil {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s %s\n", s.Kind, s.Name()); err != nil {
			return err
		}
		if s.Struct == nil {
			if _, err := fmt.Fprintln(w, "  <no struct body>"); err != nil {
				return err
			}
			continue
		}
		if len(s.Struct.FieldList) == 0 {
			if _, err := fmt.Fprintln(w, "  <empty>"); err != nil {
				return err
			}
			continue
		}
		for i, f := range s.Struct.FieldList {
			tag := ""
			if i < len(s.Struct.TagList) && s.Struct.TagList[i] != nil {
				tag = " " + s.Struct.TagList[i].Value
				if s.Kind == syntax.GoneBits {
					tag = " :" + tag // bit width
				}
			}
			var err error
			if f.Name == nil {
				_, err = fmt.Fprintf(w, "  embedded %s%s\n", syntax.String(f.Type), tag)
			} else {
				_, err = fmt.Fprintf(w, "  field %s %s%s\n", f.Name.Value, syntax.String(f.Type), tag)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteSchema writes DumpSchema output to <dir>/<pkgPath>.schema.
func WriteSchema(p *Plan, dir, pkgPath string) error {
	var buf strings.Builder
	if err := DumpSchema(&buf, p); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	name := filepath.Join(dir, objabi.GonePathName(pkgPath)+".schema")
	return os.WriteFile(name, []byte(buf.String()), 0o644)
}

// WritePackage writes every file after lowering to
// <dir>/<pkgPath>/<basename>.go.
//
// The result is ordinary Go (build constraints and comments are not preserved
// by the syntax printer), suitable for inspection and for an independent
// `go/parser` check with the stock toolchain.
func WritePackage(files []*syntax.File, dir, pkgPath string) error {
	pkgDir := filepath.Join(dir, objabi.GonePathName(pkgPath))
	if err := os.MkdirAll(pkgDir, 0o777); err != nil {
		return err
	}

	names := dumpFileNames(files)
	for i, f := range files {
		if f == nil {
			continue
		}
		name := names[i]

		var buf strings.Builder
		if _, err := syntax.Fprint(&buf, f, 0); err != nil {
			return err
		}
		if !strings.HasSuffix(buf.String(), "\n") {
			buf.WriteByte('\n')
		}
		if err := os.WriteFile(filepath.Join(pkgDir, name), []byte(buf.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// materializedFormat is the version of materialize.json. Format 2 maps every
// materialized declaration back to its .gone source with a //line directive;
// readers must reject a version they do not know.
const materializedFormat = 2

// MaterializedManifest describes one package materialized for external
// tools. It is written to materialize.json next to the materialized files.
//
// The format is intentionally small and stable: tools must not parse Go
// source names out of the directory layout, because a .gone file is written
// as .go and may collide with a real file of the package (a_1.go and so on).
type MaterializedManifest struct {
	Format  int                `json:"format"`
	Package string             `json:"package"`
	Files   []MaterializedFile `json:"files"`
}

// MaterializedFile maps one source file of the package to the plain Go file
// written for it. Both names are base names; the directory is the package
// directory below the materialization root.
type MaterializedFile struct {
	Source string `json:"source"`
	Output string `json:"output"`
	// Generated is set for a plain .go source a generator added
	// declarations to: a file, relative to the package directory, with
	// those declarations alone and the imports they use. Output has them
	// too, so the directory stays the whole package; a tool that reads the
	// .go source itself, not Output (the editor), adds Generated to it.
	Generated string `json:"generated,omitempty"`
}

// materializedGenDir is the directory, below the package directory, of the
// Generated files. The go command ignores a directory whose name starts
// with "_", so the package directory stays one package.
const materializedGenDir = "_gen"

// WriteMaterialized writes the package after lowering and generation to
// <dir>/<pkgPath>/ as plain Go, plus materialize.json describing the mapping
// from source files to the written files.
//
// This is the supported input for external generators: unlike the debug dumps,
// the manifest is part of the contract. Build constraints and comments are not
// preserved by the syntax printer; the file set is the one the compiler was
// given, so a materialized package contains exactly the files selected for the
// current GOOS/GOARCH/build tags.
//
// generated are the declarations the generators added (Plan.Generated):
// they are written as generated code whatever their position (see
// writeMaterializedFile).
func WriteMaterialized(files []*syntax.File, generated []syntax.Decl, dir, pkgPath string) error {
	pkgDir := filepath.Join(dir, objabi.GonePathName(pkgPath))
	if err := os.MkdirAll(pkgDir, 0o777); err != nil {
		return err
	}

	gen := make(map[syntax.Decl]bool, len(generated))
	for _, d := range generated {
		gen[d] = true
	}
	names := dumpFileNames(files)
	embedded := embeddedInGo(files, gen)
	m := MaterializedManifest{
		Format:  materializedFormat,
		Package: pkgPath,
		Files:   make([]MaterializedFile, 0, len(files)),
	}
	for i, f := range files {
		if f == nil {
			continue
		}
		name := names[i]

		f := f
		if strings.HasSuffix(materializedSourceName(f, i), GoneFileExt) {
			f = stubEmbedded(f, gen, embedded)
		}
		var buf strings.Builder
		if err := writeMaterializedFile(&buf, f, gen); err != nil {
			return err
		}
		if !strings.HasSuffix(buf.String(), "\n") {
			buf.WriteByte('\n')
		}
		if err := writeFileAtomic(filepath.Join(pkgDir, name), []byte(buf.String())); err != nil {
			return err
		}
		mf := MaterializedFile{
			Source: materializedSourceName(f, i),
			Output: name,
		}
		if !strings.HasSuffix(mf.Source, GoneFileExt) {
			var gb strings.Builder
			if ok, err := writeGeneratedPart(&gb, stubEmbedded(f, gen, embedded), gen); err != nil {
				return err
			} else if ok {
				genDir := filepath.Join(pkgDir, materializedGenDir)
				if err := os.MkdirAll(genDir, 0o777); err != nil {
					return err
				}
				if err := writeFileAtomic(filepath.Join(genDir, name), []byte(gb.String())); err != nil {
					return err
				}
				mf.Generated = materializedGenDir + "/" + name
			}
		}
		m.Files = append(m.Files, mf)
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(filepath.Join(pkgDir, "materialize.json"), data)
}

// writeMaterializedFile prints a materialized file and preserves the doc
// comments of top-level declarations. The syntax printer itself drops all
// comments, but external generators such as gog:"input" read annotations from
// doc comments, so those must survive materialization.
//
// gen marks the declarations a generator added. Besides them, a declaration
// at the position of one written before it is taken for generated code (the
// declarations of lowering share the position of their entity).
func writeMaterializedFile(w io.Writer, f *syntax.File, gen map[syntax.Decl]bool) error {
	if f == nil {
		return nil
	}
	if f.PkgName != nil {
		if _, err := fmt.Fprintf(w, "package %s\n\n", f.PkgName.Value); err != nil {
			return err
		}
	}
	// A grouped const, var or type declaration prints as its spec alone, so
	// the group's keyword and parentheses are written here; the group keeps
	// iota and the implicit repetition of a const spec.
	seen := make(map[string]bool) // source positions of the user's declarations
	genFile := ""
	var open *syntax.Group
	closeGroup := func() error {
		if open == nil {
			return nil
		}
		open = nil
		_, err := fmt.Fprintln(w, ")")
		return err
	}
	for _, d := range f.DeclList {
		kw, g := materializedGroup(d)
		if g != open {
			if err := closeGroup(); err != nil {
				return err
			}
			if g != nil {
				if _, err := fmt.Fprintf(w, "%s (\n", kw); err != nil {
					return err
				}
				open = g
			}
		}
		// Map the materialized declaration back to its .gone
		// source. Generated declarations share the entity position, so they
		// are kept out of the source line map: their directive names
		// <file>.gen.go, at the line and column of the entity they were
		// generated for, so that tools can lead from generated code to it.
		//
		// A generator may place its declaration elsewhere than at the
		// entity: the ecs:"a" accessors are at the field they read, which
		// starts no declaration of the user. It is still generated code.
		goneFile, goneLine, goneCol := "", 0, 0
		generated := gen[d]
		if g == nil {
			// A generator that wrote no //line directive leaves its
			// declaration in GeneratedFileName, at a line of its own text:
			// no position of the source either.
			if pos := d.Pos(); pos.IsKnown() && pos.RelFilename() != "" && !(generated && pos.RelFilename() == GeneratedFileName) {
				goneFile, goneLine = pos.RelFilename(), int(pos.RelLine())
				key := fmt.Sprintf("%s:%d", goneFile, goneLine)
				if generated || seen[key] {
					goneFile = goneFile + ".gen.go"
					goneCol = int(pos.RelCol())
					// A declaration on the line of a //line directive with a
					// column (LineCol) is at that column: the directive
					// names the identifier it was generated for, while the
					// declaration's own position is past "func".
					if b := pos.Base(); goneCol > 0 && b != nil && !b.IsFileBase() && pos.Line() == b.Pos().Line() {
						goneCol = int(b.Col())
					}
				} else {
					seen[key] = true
					if genFile == "" {
						genFile = goneFile
					}
				}
			} else if genFile != "" {
				goneFile, goneLine = genFile+".gen.go", 1
			}
			if goneLine < 1 {
				goneLine = 1
			}
		}
		// The doc comment is looked up by the line of the declaration in
		// the file it was parsed from; a generated declaration was parsed
		// from the generator's text, and its line there would pick up an
		// unrelated comment of the user's file.
		if doc := DocText(f, d.Pos()); doc != "" && !generated {
			for _, line := range strings.Split(doc, "\n") {
				if line == "" {
					if _, err := fmt.Fprintln(w, "//"); err != nil {
						return err
					}
					continue
				}
				if _, err := fmt.Fprintf(w, "// %s\n", line); err != nil {
					return err
				}
			}
		}
		if goneFile != "" && goneCol > 0 {
			if _, err := fmt.Fprintf(w, "//line %s:%d:%d\n", goneFile, goneLine, goneCol); err != nil {
				return err
			}
		} else if goneFile != "" {
			if _, err := fmt.Fprintf(w, "//line %s:%d\n", goneFile, goneLine); err != nil {
				return err
			}
		}
		if imp, ok := d.(*syntax.ImportDecl); ok {
			if imp.Path == nil {
				continue
			}
			if imp.LocalPkgName != nil {
				if _, err := fmt.Fprintf(w, "import %s %s\n", imp.LocalPkgName.Value, imp.Path.Value); err != nil {
					return err
				}
			} else {
				if _, err := fmt.Fprintf(w, "import %s\n", imp.Path.Value); err != nil {
					return err
				}
			}
			continue
		}
		if _, err := syntax.Fprint(w, d, 0); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return closeGroup()
}

// writeGeneratedPart writes the declarations the generators added to f, a
// plain .go source, with the imports of f they name, and reports whether
// there were any. The editor reads the .go source from disk, not its
// materialized copy: the methods generated for a type declared there are
// added to the package as a file of their own.
func writeGeneratedPart(w io.Writer, f *syntax.File, gen map[syntax.Decl]bool) (bool, error) {
	if f == nil || f.PkgName == nil {
		return false, nil
	}
	var decls []syntax.Decl
	used := make(map[string]bool)
	for _, d := range f.DeclList {
		if !gen[d] {
			continue
		}
		if _, ok := d.(*syntax.ImportDecl); ok {
			continue
		}
		decls = append(decls, d)
		syntax.Inspect(d, func(n syntax.Node) bool {
			if name, ok := n.(*syntax.Name); ok {
				used[name.Value] = true
			}
			return true
		})
	}
	if len(decls) == 0 {
		return false, nil
	}
	if _, err := fmt.Fprintf(w, "package %s\n\n", f.PkgName.Value); err != nil {
		return false, err
	}
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := ""
		if imp.LocalPkgName != nil {
			name = imp.LocalPkgName.Value
		}
		local := name
		if local == "" {
			local = PackageName(path)
		}
		// Generated code names a package by the name the file imports it
		// by, never through "." or "_".
		if local == "_" || local == "." || !used[local] {
			continue
		}
		if name != "" {
			_, err = fmt.Fprintf(w, "import %s %s\n", name, imp.Path.Value)
		} else {
			_, err = fmt.Fprintf(w, "import %s\n", imp.Path.Value)
		}
		if err != nil {
			return false, err
		}
		used[local] = false // once, if the file imports it twice
	}
	var open *syntax.Group
	for _, d := range decls {
		kw, g := materializedGroup(d)
		if g != open {
			if open != nil {
				if _, err := fmt.Fprintln(w, ")"); err != nil {
					return false, err
				}
			}
			if g != nil {
				if _, err := fmt.Fprintf(w, "%s (\n", kw); err != nil {
					return false, err
				}
			}
			open = g
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return false, err
		}
		if _, err := syntax.Fprint(w, d, 0); err != nil {
			return false, err
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return false, err
		}
	}
	if open != nil {
		if _, err := fmt.Fprintln(w, ")"); err != nil {
			return false, err
		}
	}
	return true, nil
}

// materializedGroup returns the keyword and group of a grouped const, var or
// type declaration; imports are written one by one and need none.
func materializedGroup(d syntax.Decl) (string, *syntax.Group) {
	switch d := d.(type) {
	case *syntax.ConstDecl:
		return "const", d.Group
	case *syntax.VarDecl:
		return "var", d.Group
	case *syntax.TypeDecl:
		return "type", d.Group
	}
	return "", nil
}

// embeddedInGo returns the structs of plain .go sources that a generator
// embedded a struct of its own in (Context.Embed), with the names this adds:
// of the field, and of the fields promoted from it.
func embeddedInGo(files []*syntax.File, gen map[syntax.Decl]bool) map[string]map[string]bool {
	structs := make(map[string]*syntax.StructType)
	for d := range gen {
		if td, ok := d.(*syntax.TypeDecl); ok {
			if st, ok := td.Type.(*syntax.StructType); ok {
				structs[td.Name.Value] = st
			}
		}
	}
	var out map[string]map[string]bool
	for i, f := range files {
		if f == nil || len(structs) == 0 || strings.HasSuffix(materializedSourceName(f, i), GoneFileExt) {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || gen[d] {
				continue
			}
			st, ok := td.Type.(*syntax.StructType)
			if !ok {
				continue
			}
			for _, fld := range st.FieldList {
				n, ok := fld.Type.(*syntax.Name)
				// Embed puts the field at the type; one the user wrote is in
				// the source.
				if fld.Name != nil || !ok || structs[n.Value] == nil || fld.Pos() != td.Pos() {
					continue
				}
				names := map[string]bool{n.Value: true}
				for _, pf := range structs[n.Value].FieldList {
					if pf.Name != nil {
						names[pf.Name.Value] = true
					}
				}
				if out == nil {
					out = make(map[string]map[string]bool)
				}
				out[td.Name.Value] = names
			}
		}
	}
	return out
}

// stubEmbedded returns f with the bodies of the generated methods that use
// an embedded field of embeddedInGo replaced. The editor reads the struct
// from its .go source, where the field is not, and would show errors in
// generated code that compiles (R96). Tools need only the signatures. The
// new declarations are added to gen.
func stubEmbedded(f *syntax.File, gen map[syntax.Decl]bool, embedded map[string]map[string]bool) *syntax.File {
	if len(embedded) == 0 {
		return f
	}
	out := *f
	out.DeclList = slices.Clone(f.DeclList)
	for i, d := range out.DeclList {
		fd, ok := d.(*syntax.FuncDecl)
		if !ok || !gen[d] || fd.Recv == nil || fd.Body == nil {
			continue
		}
		recv := syntax.Unparen(fd.Recv.Type)
		if p, ok := recv.(*syntax.Operation); ok && p.Op == syntax.Mul && p.Y == nil {
			recv = syntax.Unparen(p.X)
		}
		n, ok := recv.(*syntax.Name)
		if !ok || embedded[n.Value] == nil {
			continue
		}
		uses := false
		syntax.Inspect(fd.Body, func(x syntax.Node) bool {
			if s, ok := x.(*syntax.SelectorExpr); ok && embedded[n.Value][s.Sel.Value] {
				uses = true
			}
			return !uses
		})
		if !uses {
			continue
		}
		stub := *fd
		stub.Body = panicBody(fmt.Sprintf("the compiler embeds fields in %s that its source does not have", n.Value))
		out.DeclList[i] = &stub
		gen[&stub] = true
	}
	return &out
}

// panicBody returns the body { panic(msg) }.
func panicBody(msg string) *syntax.BlockStmt {
	decls, err := ParseGenerated(fmt.Sprintf("package p\n\nfunc _() { panic(%q) }\n", msg))
	if err != nil {
		panic(err)
	}
	return decls[0].(*syntax.FuncDecl).Body
}

// materializedSourceName is the base name of the source file, or a synthetic
// name when the parser did not record one (unit tests, stdin). It follows the
// same fallback as dumpFileNames.
func materializedSourceName(f *syntax.File, i int) string {
	if f != nil {
		if pos := f.Pos(); pos.IsKnown() && pos.Base() != nil {
			name := filepath.Base(pos.FileBase().Filename())
			if name != "" && name != "." && name != string(filepath.Separator) {
				return name
			}
		}
	}
	return fmt.Sprintf("file%d.go", i)
}

func writeFileAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, name)
}

// dumpFileNames returns the dump file name for every non-nil file.
//
// The dump is plain Go, so a .gone file is dumped as .go (a.gone -> a.go) so
// tools (and humans) do not mistake it for GONE source. That can collide with
// another file of the package (a.go), and so can the fallback names. Names
// taken verbatim from the source are reserved first; a derived name that
// collides gets a numeric suffix (a_1.go). Comparison ignores case, so the
// result is also unique on case-insensitive file systems. The result depends
// only on the file names and their order, never on map iteration.
func dumpFileNames(files []*syntax.File) []string {
	names := make([]string, len(files))
	derived := make([]bool, len(files))
	for i, f := range files {
		if f == nil {
			continue
		}
		name := ""
		if pos := f.Pos(); pos.IsKnown() && pos.Base() != nil {
			name = filepath.Base(pos.FileBase().Filename())
		}
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = fmt.Sprintf("file%d.go", i)
			derived[i] = true
		}
		if strings.HasSuffix(name, GoneFileExt) {
			name = strings.TrimSuffix(name, GoneFileExt) + ".go"
			derived[i] = true
		}
		if !strings.HasSuffix(name, ".go") {
			name += ".go"
			derived[i] = true
		}
		names[i] = name
	}

	used := make(map[string]bool)
	for _, pass := range []bool{false, true} {
		for i, f := range files {
			if f == nil || derived[i] != pass {
				continue
			}
			name := names[i]
			stem := strings.TrimSuffix(name, ".go")
			for n := 1; used[strings.ToLower(name)]; n++ {
				name = fmt.Sprintf("%s_%d.go", stem, n)
			}
			used[strings.ToLower(name)] = true
			names[i] = name
		}
	}
	return names
}
