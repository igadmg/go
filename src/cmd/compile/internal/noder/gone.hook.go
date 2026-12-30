// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"fmt"
	"io"
	"os"
	"slices"

	"internal/buildcfg"

	"cmd/compile/internal/base"
	"cmd/compile/internal/gone"
	bitsgen "cmd/compile/internal/gone/gen/bits"
	ecsgen "cmd/compile/internal/gone/gen/ecs"
	enumgen "cmd/compile/internal/gone/gen/enum"
	lazygen "cmd/compile/internal/gone/gen/lazy"
	operatorgen "cmd/compile/internal/gone/gen/operator"
	"cmd/compile/internal/importer"
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
	"cmd/internal/objabi"
)

func init() {
	// operator runs first: it attaches //gone: directives to the declaration
	// that follows them and must see only declarations from the source.
	gone.Register(operatorgen.New())
	gone.Register(bitsgen.New())
	gone.Register(ecsgen.New())
	gone.Register(lazygen.New())
	gone.Register(enumgen.New())
}

// goneParseMode parses .gone files as GONE source (syntax.Gone: the GONE
// keywords and declarations, //gone: directives) and retains their comments:
// annotation generators read doc tags (for example // lazy:"set") from
// File.Comments. Plain .go files are parsed as plain Go, as upstream, and pay
// nothing.
//
// The decision is made by the name the file has in its package: under
// -overlay cmd/go passes a replacement file whose name need not end in
// .gone, and maps it back to the package file with a -trimpath rewrite.
func goneParseMode(filename string) syntax.Mode {
	if !gone.IsGoneFile(filename) && !gone.IsGoneFile(objabi.AbsFile(base.Ctxt.Pathname, filename, base.Flag.TrimPath)) {
		return 0
	}
	gone.MarkGoneSource(filename)
	return syntax.SaveComments | syntax.Gone
}

// goneErrorCount reports the number of errors reported so far. It is a
// variable so tests can simulate earlier parse errors without touching the
// compiler's global error state.
var goneErrorCount = base.Errors

// goneProcess is the single integration point between the compiler and the
// GONE front-end.
//
// It runs on the already parsed syntax tree, before types2: it builds the
// plan, lowers GONE declarations, runs the generators (on syntax only, D81)
// and writes the dumps requested by flags. A package that uses neither GONE
// declarations nor annotations has an empty plan: only void and none are
// lowered. It is dumped and materialized all the same: external generators
// need the view of a .gone file with plain Go, or with annotations that no
// generator of the compiler takes.
//
// The call site is marked with the hook comment in noder.go, next to
// LoadPackage's call to unified.
func goneProcess(m *posMap, noders []*noder) {
	if goneErrorCount() != 0 {
		// Parse errors were already reported, and the trees may contain
		// BadExpr/BadStmt nodes. LoadPackage only stops on a nil file; the
		// type check stops later. Lowering and generators must never see a
		// broken tree, so leave the package to the type checker as is.
		return
	}

	files := make([]*syntax.File, 0, len(noders))
	for _, p := range noders {
		if p.file != nil {
			files = append(files, p.file)
		}
	}

	plan := gone.NewPlan(files)
	plan.SetPkgPath(base.Ctxt.Pkgpath)
	plan.PkgDir = base.Flag.GonePkgDir
	plan.DumpOnly = base.Flag.GoneDumpGen != "" || base.Flag.GoneMaterialize != ""
	plan.ReadOnly = base.Flag.GoneStateRO
	plan.Checked = func(f func()) { goneChecked = append(goneChecked, f) }

	sink := goneSink{m: m}
	// Whether or not a generator takes the package: the misspelled key may be
	// the one it looks for (D132). Before lowering, which adds tags of its own.
	gone.CheckECSTags(files, sink)
	gone.CheckReservedNames(files, sink)
	if !plan.Empty() {
		// The schema describes the source declarations, before lowering adds
		// runtime marker fields.
		if dir := base.Flag.GoneDumpSchema; dir != "" {
			// plan.PkgPath, not base.Ctxt.Pkgpath: dumps of a main package are
			// named like its manifest ("main"), DF14.
			if err := gone.WriteSchema(plan, dir, plan.PkgPath); err != nil {
				sink.Errorf(syntax.Pos{}, "writing GONE schema: %v", err)
			}
		}

		imports := &goneImports{imp: &goneImporter{packages: make(map[string]*types2.Package)}, files: plan.Files}
		// Generated code names an unaliased import by the name its package
		// declares, not by the last element of its path (O2).
		gone.SetPackageNames(imports.PackageName)
		plan.Lower(sink)
		plan.Imports = imports

		plan.Generate(sink)
		goneSpecs = plan.Specs
		goneGenerated = plan.Generated()
	}

	// After generation, so generators and the schema see void and none as
	// written; before the dumps, the materialized view and types2, which
	// see plain Go (D83).
	gone.LowerValueKeywords(plan.Files, sink)
	goneFailed = goneErrorCount() != 0

	if dir := base.Flag.GoneDumpGen; dir != "" {
		if err := gone.WritePackage(plan.Files, dir, plan.PkgPath); err != nil {
			sink.Errorf(syntax.Pos{}, "writing generated GONE package: %v", err)
		}
	}
	if dir := base.Flag.GoneMaterialize; dir != "" {
		if goneErrorCount() != 0 {
			// Lowering or a generator failed: the trees still hold GONE
			// declarations, and external generators would read the view as
			// broken Go. Write no manifest, so the driver reports these
			// errors instead of a parse error in the view.
			return
		}
		// plan.PkgPath is "main" for a main package (DF14); the driver
		// keys materialized packages by their real import path.
		if err := gone.WriteMaterialized(plan.Files, plan.Generated(), dir, materializePkgPath(), base.Flag.GoneMarks); err != nil {
			sink.Errorf(syntax.Pos{}, "materializing GONE package: %v", err)
		} else {
			materializeDone()
		}
	}
	if dir := base.Flag.GoneDebugSrc; dir != "" && !goneFailed && !plan.Empty() {
		// The last step: what is written is what types2 gets.
		var err error
		goneDebugSources, err = plan.WriteDebugSources(dir)
		if err != nil {
			sink.Errorf(syntax.Pos{}, "writing generated GONE code for the debugger: %v", err)
		}
		goneGenerated = plan.Generated()
	}
}

// materializePkgPath is the directory/manifest name of a materialized
// package. cmd/go compiles a main package with -p main, so the driver passes
// its real import path explicitly; without it, use the compiler's path.
func materializePkgPath() string {
	if base.Flag.GonePkgPath != "" {
		return base.Flag.GonePkgPath
	}
	return base.Ctxt.Pkgpath
}

// goneImporter reads export data through the compiler's import config.
//
// It deliberately does not use noder.gcimports: that importer registers
// packages in typecheck.Target and asserts unified-IR invariants that only
// hold after the real import phase has started. GONE generation runs before
// that.
type goneImporter struct {
	packages map[string]*types2.Package
}

var _ types2.Importer = (*goneImporter)(nil)

func (i *goneImporter) Import(path string) (*types2.Package, error) {
	return importer.Import(i.packages, path, "", func(path string) (io.ReadCloser, error) {
		file := base.Flag.Cfg.PackageFile[path]
		if file == "" {
			return nil, fmt.Errorf("no export data for %q", path)
		}
		return os.Open(file)
	})
}

// goneSink maps syntax positions to compiler positions and reports GONE
// diagnostics through the usual compiler error path.
type goneSink struct {
	m *posMap
}

var _ gone.Sink = goneSink{}

func (s goneSink) Errorf(pos syntax.Pos, format string, args ...any) {
	base.ErrorfAt(s.m.makeXPos(pos), 0, format, args...)
}

// goneImports describes imported struct types for generators (gone.Imports)
// from export data, without a type check of the package being compiled.
type goneImports struct {
	imp   *goneImporter
	files []*syntax.File  // of the package being compiled, lowered
	local *types2.Package // its declarations (localPackage)
}

var _ gone.Imports = (*goneImports)(nil)

// PackageName returns the name the package of path declares.
func (g *goneImports) PackageName(path string) (string, bool) {
	pkg, err := g.imp.Import(path)
	if err != nil || pkg == nil {
		return "", false
	}
	return pkg.Name(), true
}

func (g *goneImports) Struct(path, name string) (*gone.ImportedStruct, bool) {
	pkg, err := g.imp.Import(path)
	if err != nil || pkg == nil {
		return nil, false
	}
	tn, ok := pkg.Scope().Lookup(name).(*types2.TypeName)
	if !ok {
		return nil, false
	}
	st, ok := tn.Type().Underlying().(*types2.Struct)
	if !ok {
		return nil, false
	}
	out := &gone.ImportedStruct{PkgName: pkg.Name(), Fields: make([]gone.ImportedField, 0, st.NumFields())}
	if n, ok := types2.Unalias(tn.Type()).(*types2.Named); ok {
		for i := 0; i < n.NumMethods(); i++ {
			out.Methods = append(out.Methods, n.Method(i).Name())
		}
		slices.Sort(out.Methods)
	}
	_, out.Registered = pkg.Scope().Lookup(name + "_Type").(*types2.Var)
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		var typePkgs []gone.ImportedPackage
		seenPkg := make(map[string]bool)
		field := gone.ImportedField{
			Name:     f.Name(),
			Embedded: f.Embedded(),
			Exported: f.Exported(),
			Tag:      st.Tag(i),
		}
		field.Type = types2.TypeString(f.Type(), func(p *types2.Package) string {
			if p == nil {
				return ""
			}
			if !seenPkg[p.Path()] {
				seenPkg[p.Path()] = true
				typePkgs = append(typePkgs, gone.ImportedPackage{Path: p.Path(), Name: p.Name()})
			}
			return p.Path()
		})
		field.TypePackages = typePkgs
		t := types2.Unalias(f.Type())
		if p, ok := t.(*types2.Pointer); ok {
			field.Pointer = true
			t = types2.Unalias(p.Elem())
		}
		if n, ok := t.(*types2.Named); ok && n.TypeArgs().Len() == 0 && n.Obj().Pkg() != nil {
			field.TypePath = n.Obj().Pkg().Path()
			field.TypePkgName = n.Obj().Pkg().Name()
			field.TypeName = n.Obj().Name()
		}
		out.Fields = append(out.Fields, field)
	}
	return out, true
}

// Named describes any imported named type from its types2 type (R12).
func (g *goneImports) Named(path, name string) (gone.ImportedNamed, bool) {
	pkg, err := g.imp.Import(path)
	if err != nil || pkg == nil {
		return gone.ImportedNamed{}, false
	}
	tn, ok := pkg.Scope().Lookup(name).(*types2.TypeName)
	if !ok {
		return gone.ImportedNamed{}, false
	}
	var out gone.ImportedNamed
	if n, ok := types2.Unalias(tn.Type()).(*types2.Named); ok {
		for i := 0; i < n.NumMethods(); i++ {
			out.Methods = append(out.Methods, n.Method(i).Name())
		}
		slices.Sort(out.Methods)
	}
	out.HoldsRefs = goneHoldsRefs(tn.Type(), make(map[*types2.Named]bool))
	if a, ok := tn.Type().(*types2.Alias); ok && a.TypeParams().Len() == 0 && goneAliasWalkable(a.Rhs()) {
		out.AliasImports = make(map[string]string)
		quals := make(map[*types2.Package]string)
		out.Alias = types2.TypeString(types2.Unalias(a), func(p *types2.Package) string {
			q, ok := quals[p]
			if !ok {
				q = fmt.Sprintf("p%d", len(quals))
				quals[p] = q
				out.AliasImports[q] = p.Path()
			}
			return q
		})
	}
	return out, true
}

// goneAliasWalkable reports whether code of another package can walk the
// ids of t: no field of a struct literal type on the way is unexported
// (R24). A named type is walked through its own methods.
func goneAliasWalkable(t types2.Type) bool {
	switch t := types2.Unalias(t).(type) {
	case *types2.Slice:
		return goneAliasWalkable(t.Elem())
	case *types2.Array:
		return goneAliasWalkable(t.Elem())
	case *types2.Map:
		return goneAliasWalkable(t.Key()) && goneAliasWalkable(t.Elem())
	case *types2.Struct:
		for i := 0; i < t.NumFields(); i++ {
			f := t.Field(i)
			if goneHoldsRefs(f.Type(), make(map[*types2.Named]bool)) && (!f.Exported() || !goneAliasWalkable(f.Type())) {
				return false
			}
		}
	}
	return true
}

// goneEcsPath is the path of the ECS runtime package.
const goneEcsPath = "ecs"

// goneHoldsRefs reports whether a value of type t holds ecs ids that
// EcsRemapIds follows (gone.ImportedNamed.HoldsRefs).
func goneHoldsRefs(t types2.Type, seen map[*types2.Named]bool) bool {
	switch t := types2.Unalias(t).(type) {
	case *types2.Named:
		if seen[t] {
			return false // a recursive type settles on its other parts
		}
		seen[t] = true
		if obj := t.Obj(); obj.Pkg() != nil && obj.Pkg().Path() == goneEcsPath {
			switch obj.Name() {
			case "Ref":
				return true
			case "Id":
				return false // a raw id is not followed (D64)
			}
		}
		remap, clone := false, false
		for i := 0; i < t.NumMethods(); i++ {
			switch t.Method(i).Name() {
			case "EcsRemapIds":
				remap = true
			case "EcsCloneIds":
				clone = true
			}
		}
		if remap && clone {
			return true
		}
		return goneHoldsRefs(t.Underlying(), seen)
	case *types2.Pointer:
		return false // a pointer is not followed (D76)
	case *types2.Slice:
		return goneHoldsRefs(t.Elem(), seen)
	case *types2.Array:
		return goneHoldsRefs(t.Elem(), seen)
	case *types2.Map:
		return goneHoldsRefs(t.Key(), seen) || goneHoldsRefs(t.Elem(), seen)
	case *types2.Struct:
		for i := 0; i < t.NumFields(); i++ {
			if goneHoldsRefs(t.Field(i).Type(), seen) {
				return true
			}
		}
	}
	// Functions, channels, interfaces, type parameters (D60).
	return false
}

// goneSpecs are the GONE declarations of the package being compiled, kept
// for the checks that need the full type check (goneCheckTypes).
var goneSpecs []*gone.Spec

// goneGenerated are the declarations the generators added to the package.
var goneGenerated []syntax.Decl

// goneDebugSources are the files the generated code is positioned in, with
// -gone-debug-src. An error in it is still reported at the source.
var goneDebugSources gone.DebugSources

// goneFailed is whether goneProcess reported errors.
var goneFailed bool

// goneFollowsError reports whether a type error at pos only follows from an
// error goneProcess reported: a generator goes on after an error, and what it
// makes of a wrong declaration need not compile. The errors it reported fail
// the build anyway.
func goneFollowsError(pos syntax.Pos) bool {
	return goneFailed && pos.IsKnown() && pos.FileBase().Filename() == gone.GeneratedFileName
}

// goneChecked are the functions to run once the package has passed the type
// check (gone.Context.AfterCheck).
var goneChecked []func()

// goneCheckTypes runs the GONE checks that need types2 information, after
// the full type check of the package. A bit field of an imported type is
// known only here (gone.CheckBitsType), and so is what is done with a query
// field that is only read (checkReadFields), and what is made and freed
// (checkCommandsMake, checkFree). If all is well, it runs what the generators left for
// after the check (goneChecked).
func goneCheckTypes(m *posMap, files []*syntax.File, info *types2.Info) {
	sink := goneSink{m: m}
	checkReadFields(files, info, goneGenerated, sink)
	checkCommandsMake(info, sink)
	checkFree(info, sink)
	sizes := types2.SizesFor("gc", buildcfg.GOARCH)
	for _, spec := range goneSpecs {
		if spec == nil || spec.Kind != syntax.GoneBits {
			continue
		}
		for _, f := range spec.Bits {
			if f.Result == nil {
				continue
			}
			t := f.Result.GetTypeInfo().Type
			if t == nil {
				continue
			}
			// The accessors compile for an integer or a floating-point type
			// only.
			info := gone.BitsTypeInfo{Type: t.String(), What: "non-integer"}
			if u, ok := t.Underlying().(*types2.Basic); ok {
				switch {
				case u.Kind() == types2.Uintptr:
					info.Platform = true
				case u.Info()&types2.IsInteger != 0:
					info.Integer = true
					info.Size = int(sizes.Sizeof(u)) * 8
				case u.Info()&types2.IsFloat != 0:
					info.What = "floating-point"
				}
			}
			gone.CheckBitsType(spec, f, info, sink)
		}
	}
	if goneErrorCount() == 0 {
		for _, f := range goneChecked {
			f()
		}
	}
	goneChecked = nil
}

// materializeDone ends a -gone-materialize compile once the view is written
// (D93). The driver reads only the view and its manifest; the type check and
// the back end would build an object file nobody uses, and for a large
// package they are nearly all of the time. The view comes before the type
// check anyway, so a package that refers to what an external generator has
// not produced yet is materialized just the same.
//
// The compile leaves no object file, so the go command reports the build
// as failed. A -gone-materialize build is never a cache hit (DF14), and the
// driver goes by the manifest, not by the exit status.
var materializeDone = func() {
	base.FlushErrors()
	base.Exit(0)
}
