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
	terrors "internal/types/errors"

	"cmd/compile/internal/base"
	"cmd/compile/internal/gone"
	bitsgen "cmd/compile/internal/gone/gen/bits"
	ecsgen "cmd/compile/internal/gone/gen/ecs"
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
	if !gone.Enabled() {
		return 0 // GONE disabled: the GONE syntax is reported as errors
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
// plan, lowers GONE declarations, runs a shallow type check only if some
// active generator needs types, runs the generators and writes the dumps
// requested by flags. For a package that uses neither GONE declarations nor
// annotations, NewPlan returns an empty plan and nothing happens.
//
// The call site is marked with the hook comment in noder.go, next to
// LoadPackage's call to unified.
func goneProcess(m *posMap, noders []*noder) {
	if !gone.Enabled() {
		return
	}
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

	sink := goneSink{m: m}
	if plan.Empty() {
		// A .gone file may contain only plain Go, or only annotations no
		// active generator consumes. External generators still need the
		// materialized view, so write it even when there is no GONE work.
		if dir := base.Flag.GoneMaterialize; dir != "" {
			// plan.PkgPath is "main" for a main package (DF14); the driver
			// keys materialized packages by their real import path.
			if err := gone.WriteMaterialized(files, dir, materializePkgPath()); err != nil {
				sink.Errorf(syntax.Pos{}, "materializing GONE package: %v", err)
			}
		}
		return
	}

	// The schema describes the source declarations, before lowering adds
	// runtime marker fields.
	if dir := base.Flag.GoneDumpSchema; dir != "" {
		// plan.PkgPath, not base.Ctxt.Pkgpath: dumps of a main package are
		// named like its manifest ("main"), DF14.
		if err := gone.WriteSchema(plan, dir, plan.PkgPath); err != nil {
			sink.Errorf(syntax.Pos{}, "writing GONE schema: %v", err)
		}
	}

	imports := &goneImports{imp: &goneImporter{packages: make(map[string]*types2.Package)}}
	// Generated code names an unaliased import by the name its package
	// declares, not by the last element of its path (O2).
	gone.SetPackageNames(imports.PackageName)
	plan.Lower(sink)
	plan.Imports = imports

	var oracle gone.Oracle
	if plan.NeedsTypes() {
		oracle = goneShallowCheck(m, files)
		if oracle == nil {
			// The source has errors that the full type check will report.
			// Do not run generators on a broken package.
			return
		}
	}

	plan.Generate(oracle, sink)
	goneSpecs = plan.Specs

	for _, dir := range []string{base.Flag.GoneDumpGen, base.Flag.GoneWriteGen} {
		if dir == "" {
			continue
		}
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
		if err := gone.WriteMaterialized(plan.Files, dir, materializePkgPath()); err != nil {
			sink.Errorf(syntax.Pos{}, "materializing GONE package: %v", err)
		}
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

// goneShallowCheck type-checks the package with IgnoreFuncBodies so that
// generators can resolve declaration-level type information without paying for
// a full check. It returns nil if the source has errors; the real check later
// reports them once.
func goneShallowCheck(m *posMap, files []*syntax.File) gone.Oracle {
	_ = m // reserved for future position-aware diagnostics
	ctxt := types2.NewContext()
	imp := &goneImporter{packages: make(map[string]*types2.Package)}

	var firstErr error
	conf := types2.Config{
		Context:            ctxt,
		GoVersion:          base.Flag.Lang,
		IgnoreBranchErrors: true,
		Importer:           imp,
		Sizes:              types2.SizesFor("gc", buildcfg.GOARCH),
		IgnoreFuncBodies:   true,
	}
	conf.Error = func(err error) {
		// Generated declarations may be the only user of an import. The full
		// check runs after generation and will report a genuinely unused
		// import then.
		if terr, ok := err.(types2.Error); ok && terr.Code == terrors.UnusedImport {
			return
		}
		if firstErr == nil {
			firstErr = err
		}
	}

	info := &types2.Info{
		Types:      make(map[syntax.Expr]types2.TypeAndValue),
		Defs:       make(map[*syntax.Name]types2.Object),
		Uses:       make(map[*syntax.Name]types2.Object),
		Selections: make(map[*syntax.SelectorExpr]*types2.Selection),
		Instances:  make(map[*syntax.Name]types2.Instance),
		Implicits:  make(map[syntax.Node]types2.Object),
		Scopes:     make(map[syntax.Node]*types2.Scope),
	}

	pkg, err := conf.Check(base.Ctxt.Pkgpath, files, info)
	if err != nil || firstErr != nil {
		// Materializing is the pass before the external generators: the
		// source may use what they are about to write (var _ ui.Screen =
		// MainScreen{} needs gog's Prepare), so an error here is expected.
		// The view is still written; the real build reports what remains.
		if base.Flag.GoneMaterialize == "" || pkg == nil {
			return nil
		}
	}

	return &goneOracle{info: info, pkg: pkg}
}

// goneImporter reads export data through the compiler's import config.
//
// It deliberately does not use noder.gcimports: that importer registers
// packages in typecheck.Target and asserts unified-IR invariants that only
// hold after the real import phase has started. Shallow GONE checks run before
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

// goneOracle adapts types2 information to the narrow gone.Oracle interface.
type goneOracle struct {
	info *types2.Info
	pkg  *types2.Package
}

var _ gone.Oracle = (*goneOracle)(nil)

func (o *goneOracle) typeString(t types2.Type) string {
	return types2.TypeString(t, func(p *types2.Package) string {
		if o.pkg != nil && p.Path() == o.pkg.Path() {
			return ""
		}
		return p.Name()
	})
}

func (o *goneOracle) TypeString(expr syntax.Expr) (string, bool) {
	tv, ok := o.info.Types[expr]
	if !ok || tv.Type == nil {
		return "", false
	}
	return o.typeString(tv.Type), true
}

func (o *goneOracle) UnderlyingTypeString(expr syntax.Expr) (string, bool) {
	tv, ok := o.info.Types[expr]
	if !ok || tv.Type == nil {
		return "", false
	}
	return o.typeString(types2.Unalias(tv.Type).Underlying()), true
}

func (o *goneOracle) FuncResultTypes(fd *syntax.FuncDecl) ([]string, bool) {
	if fd == nil || fd.Name == nil {
		return nil, false
	}
	obj, ok := o.info.Defs[fd.Name]
	if !ok {
		return nil, false
	}
	fn, ok := obj.(*types2.Func)
	if !ok {
		return nil, false
	}
	sig, ok := fn.Type().(*types2.Signature)
	if !ok {
		return nil, false
	}

	results := sig.Results()
	out := make([]string, results.Len())
	for i := 0; i < results.Len(); i++ {
		out[i] = o.typeString(results.At(i).Type())
	}
	return out, true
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

var _ gone.Warner = goneSink{}

// Warnf reports a warning: it is printed, the build goes on.
func (s goneSink) Warnf(pos syntax.Pos, format string, args ...any) {
	base.WarnfAt(s.m.makeXPos(pos), "warning: "+format, args...)
}

// goneImports describes imported struct types for generators (gone.Imports)
// from export data, without a type check of the package being compiled.
type goneImports struct {
	imp *goneImporter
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

var _ gone.NamedTypes = (*goneImports)(nil)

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
	if a, ok := tn.Type().(*types2.Alias); ok && a.TypeParams().Len() == 0 && out.HoldsRefs && goneAliasWalkable(a.Rhs()) {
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

// goneCheckTypes runs the GONE checks that need types2 information, after
// the full type check of the package. A bit field of an imported type is
// known only here (gone.CheckBitsType).
func goneCheckTypes(m *posMap) {
	sink := goneSink{m: m}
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
			info := gone.BitsTypeInfo{Type: t.String()}
			switch u := t.Underlying().(type) {
			case *types2.Basic:
				switch {
				case u.Kind() == types2.Uintptr:
					info.Platform = true
				case u.Info()&types2.IsInteger != 0:
					info.Integer = true
					info.Size = int(sizes.Sizeof(u)) * 8
				case u.Info()&types2.IsFloat != 0:
					info.What = "floating-point"
				case u.Info()&types2.IsComplex != 0:
					info.What = "complex"
				case u.Info()&types2.IsBoolean != 0:
					info.What = "boolean (only the predeclared bool)"
				default:
					info.What = u.String()
				}
			default:
				info.What = "non-integer"
			}
			gone.CheckBitsType(spec, f, info, sink)
		}
	}
}
