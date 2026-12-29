// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"go/types"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const (
	runtimePath = "ecs"
	runtimeName = "ecs"
)

// Generator implements the ECS world generator.
//
// Components are ordinary Go structs. For every entity:
//
//	type Mover entity { ... }
//
// the generator emits a storage type:
//
//	type MoverStorage struct { *ecs.BaseStorage; ...components... }
//	func (s *MoverStorage) Make(size ...int) Mover
//	func (s *MoverStorage) Enum() func(yield func(Mover) bool)
//
// A world declaration turns its entity list into storage fields:
//
//	type MainWorld world {
//	    Mover
//	}
//
// lowers to
//
//	type MainWorld struct {
//	    Mover MoverStorage
//	}
//
// so the storage is accessed through the entity name:
//
//	w := NewMainWorld()
//	e := w.Mover.Make()
//	block := w.Mover.Make(1000) // a block of 1000 entities
//	for e := range w.Mover.Enum() { ... }
//
// Queries take storages: EachMoverQuery(&w.Mover) returns ecs.Seq[MoverQuery].
type Generator struct{}

// New returns the ECS generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "ecs" }

// Modes: syntax for entities, queries and worlds; annotation for event
// types (ecs:"event") and components with a DTO (ecs:"dto"), which a package
// may declare without them.
func (*Generator) Modes() gone.Mode { return gone.ModeSyntax | gone.ModeAnnotation }

func (*Generator) Applicable(files []*syntax.File) bool {
	return hasEventDecl(files) || dtoSpec(files) != nil
}

// dtoSpec returns the place of the package-level declarations of a package
// that has only components for the entities of others (R77): the first struct
// of a .gone file with a field tagged ecs:"dto", or else a component of any
// file with a DTO written by hand (D108), when the package imports ecs. Without
// the import generated code has no runtime to name; the tags then do nothing,
// as in a .go file.
func dtoSpec(files []*syntax.File) *gone.Spec {
	var found *gone.Spec
	var source *syntax.File // the first .gone file
	runtime := false
	for _, f := range files {
		if f == nil {
			continue
		}
		if gone.ImportsOf(f).Has(runtimePath) {
			runtime = true
		}
		if found != nil || !gone.IsGoneSource(f) {
			continue
		}
		if source == nil {
			source = f
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok {
				continue
			}
			st, ok := td.Type.(*syntax.StructType)
			if !ok {
				continue
			}
			for i := range st.FieldList {
				if found == nil && fieldFlagsAt(st, i)&flagDto != 0 {
					found = &gone.Spec{File: f, Decl: td}
				}
			}
		}
	}
	if !runtime || source == nil {
		return nil
	}
	if found == nil {
		hand := findHandDtos(files)
		if names := slices.Sorted(maps.Keys(hand)); len(names) > 0 {
			return &gone.Spec{File: source, Decl: hand[names[0]].comp}
		}
	}
	return found
}

type entityField struct {
	name    string
	expr    string // the component in the source, without *: Name or input.Component
	key     string // canonical component identity
	pkg     string // import path of the package expr names, "" for a local type
	storage string // generated ComponentStorage field
	flags   uint32
	save    bool       // ecs:"save" here or on an overridden base field
	noAs    bool       // ecs:"a_" here or on an overridden base field: no accessors
	pos     syntax.Pos // unset for a field of an imported base
	fill    *filler    // computes a field declared by value, which has no column (D131)

	// Inheritance (D35). decls lists the levels of the chain that declare
	// the field, the entity itself or its nearest overriding base first.
	abstract    bool
	overridable bool
	decls       []fieldDecl
}

type componentMeta struct {
	field    string
	expr     string
	key      string
	fullName string // TypeDesc.Name, the key of the save schema/migrations
	save     bool   // the field is ecs:"save"
	dto      string // the component's DTO type expression, when saved
}

type entityMeta struct {
	name       string
	spec       *gone.Spec
	fields     []entityField // with inherited fields, see flattenEntity
	components []componentMeta
	dims       int // the sizes of a block of em if it has computed fields, or 0 (D131)

	info     *gone.EntityInfo
	abstract bool       // cannot be created: no storage (D35)
	rare     int        // ecs:"rare[: n]" on the MetaTag: expected copies (D41)
	chain    []ancestor // base entities, nearest first

	// A base entity of another package (D35): read from export data,
	// no spec.
	imported bool
	pkgPath  string
	at       syntax.Pos
}

// qualifier returns what file writes before a name of the package of em:
// "gfx." for a base entity of another package, or "" for a local one. An
// heir may be declared in a file that does not import the package (R70).
func (em *entityMeta) qualifier(file *syntax.File) string {
	if !em.imported {
		return ""
	}
	return importQualifier(nil, file, em.pkgPath) + "."
}

// pos is where errors about the entity are reported.
func (em *entityMeta) pos() syntax.Pos {
	if em.spec != nil {
		return em.spec.Pos()
	}
	return em.at
}

type queryField struct {
	name          string
	expr          string
	key           string
	value         bool // T, not *T: a copy, and flags has flagRead (D130)
	flags         uint32
	noAs          bool   // ecs:"a_": no accessors
	optionalGroup string // ecs:"optional: <group>": at least one field of the group must be present
}

// typ returns the declared type of f.
func (f queryField) typ() string { return fieldTypeString(f.expr, !f.value) }

type queryMeta struct {
	spec   *gone.Spec
	fields []queryField
}

func (g *Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	p := collectPackage(ctx, sink)
	outputs, err := generateEvents(p.comps, p.events, sink)
	if err != nil {
		return nil, err
	}
	p.outputs = outputs
	for _, emit := range []func() error{p.emitComponents, p.emitDtos, p.emitEntities, p.emitQueries} {
		if err := emit(); err != nil {
			return nil, err
		}
	}
	if ok, err := p.emitRegisterWorld(); err != nil {
		return nil, err
	} else if !ok {
		return p.outputs, nil
	}
	if err := p.emitWorldSaves(); err != nil {
		return nil, err
	}

	// Accessors for component fields tagged ecs:"a" (D38). They are emitted
	// after the storages so the dump reads entities first.
	p.outputs = append(p.outputs, p.generateAs()...)
	// Every id of world data is rewritten in place when Save packs the
	// worlds (D60).
	remapOut, holdsRefs := p.generateRemapIds()
	// Refs to saved entities in components that are not saved are cleared
	// after Load by the game (D55), through EcsRemapIds.
	p.outputs = append(p.outputs, p.generateClearSaveRefs(holdsRefs)...)
	p.outputs = append(p.outputs, remapOut...)
	p.checkPredeclared()

	// A dump build must not touch the source tree: the schema manifest and
	// the package meta are normal-build artifacts. Neither may a build with
	// declarations go build does not see (DF2): from _test.go files or an
	// external p_test package, it would overwrite the manifest of the
	// package proper. It still reads the manifest, so the package's own
	// types keep their versions. Nor may a package outside the main modules
	// (ReadOnly): the module cache and vendor/ are not the user's to change,
	// and go mod verify would fail.
	if !ctx.DumpOnly && !ctx.Test && !ctx.ReadOnly {
		if p.schema != nil {
			ctx.AfterCheck(p.schema.write)
		}
		if len(p.entities)+len(p.queries)+len(p.worldSpecs) > 0 {
			p.writePackageMeta()
		}
	}

	return p.outputs, nil
}

// checkPredeclared reports a declaration of the package that hides a
// predeclared name which the generated code uses: without it the errors would
// be about code that is not in the source (R78).
func (p *pkgState) checkPredeclared() {
	declared := gone.TopLevelNames(p.ctx.Files)
	for _, out := range p.outputs {
		for _, d := range out.Decls {
			syntax.Inspect(d, func(n syntax.Node) bool {
				if sel, ok := n.(*syntax.SelectorExpr); ok {
					n = sel.X
				}
				if name, ok := n.(*syntax.Name); ok && declared[name.Value] && types.Universe.Lookup(name.Value) != nil {
					p.sink.Errorf(p.firstSpec.Pos(), "ecs: the package declares %s, a predeclared name that the generated code uses: give the declaration another name", name.Value)
					delete(declared, name.Value)
				}
				return true
			})
		}
	}
}

func typeRef(e syntax.Expr, file *syntax.File) (expr, key string, pointer bool, ok bool) {
	if op, isPtr := e.(*syntax.Operation); isPtr && op.Op == syntax.Mul && op.Y == nil {
		expr, key, _, ok = typeRef(op.X, file)
		return expr, key, true, ok
	}
	switch t := e.(type) {
	case *syntax.Name:
		return t.Value, t.Value, false, true
	case *syntax.SelectorExpr:
		if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil {
			return pkg.Value + "." + t.Sel.Value, importKey(file, pkg.Value, t.Sel.Value), false, true
		}
	}
	return "", "", false, false
}

// importKey resolves a selector's package alias to its import path, so the
// same component imported under different aliases still matches.
func importKey(file *syntax.File, alias, name string) string {
	if p, ok := gone.ImportsOf(file).PathOf(alias); ok {
		return p + "." + name
	}
	return alias + "." + name
}

func lastTypeName(expr string) string {
	if i := strings.LastIndexByte(expr, '.'); i >= 0 {
		return expr[i+1:]
	}
	return expr
}

func upperCamel(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// packagePath returns the package in the full names of its types: the import
// path, or in a test without one the package's name.
func packagePath(ctx *gone.Context) string {
	if ctx.PkgPath != "" {
		return ctx.PkgPath
	}
	for _, f := range ctx.Files {
		if f != nil && f.PkgName != nil {
			return f.PkgName.Value
		}
	}
	return "p"
}

func packageName(spec *gone.Spec) string {
	if spec != nil && spec.File != nil && spec.File.PkgName != nil {
		return spec.File.PkgName.Value
	}
	return "p"
}
