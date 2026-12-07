// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"strconv"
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
// types (ecs:"event"), which a package may declare without them.
func (*Generator) Modes() gone.Mode { return gone.ModeSyntax | gone.ModeAnnotation }

func (*Generator) Applicable(files []*syntax.File) bool { return hasEventDecl(files) }

func (*Generator) NeedsTypes() bool { return false }

type entityField struct {
	name      string
	expr      string // source type expression, e.g. Name or input.Component
	key       string // canonical component identity
	pointer   bool
	component bool
	storage   string // generated ComponentStorage field
	flags     uint32
	save      bool // ecs:"save" here or on an overridden base field

	// Inheritance (D35). decls lists the levels of the chain that declare
	// the field, the entity itself or its nearest overriding base first.
	abstract    bool
	overridable bool
	decls       []fieldDecl
}

type componentMeta struct {
	field    string
	expr     string
	typeName string
	key      string
	fullName string // TypeDesc.Name, the key of the save schema/migrations
	save     bool   // some field of the column is ecs:"save"
	dto      string // the component's DTO type expression, when saved
}

type entityMeta struct {
	name       string
	spec       *gone.Spec
	fields     []entityField // with inherited fields, see flattenEntity
	components []componentMeta

	info     *gone.EntityInfo
	abstract bool       // cannot be created: no storage (D35)
	rare     int        // ecs:"rare[: n]" on the MetaTag: expected copies (D41)
	chain    []ancestor // base entities, nearest first

	// A base entity of another package (D35): read from export data,
	// referred to as qual+name ("gfx.DrawCallEntity"), no spec.
	imported bool
	qual     string
	pkgPath  string
	at       syntax.Pos
}

// typeName is the entity type as generated code of this package names it.
func (em *entityMeta) typeName() string { return em.qual + em.name }

// pos is where errors about the entity are reported.
func (em *entityMeta) pos() syntax.Pos {
	if em.spec != nil {
		return em.spec.Pos()
	}
	return em.at
}

type queryField struct {
	name    string
	expr    string
	key     string
	pointer bool
	flags   uint32
}

type queryMeta struct {
	spec   *gone.Spec
	fields []queryField
}

type componentDesc struct {
	name     string
	fullName string
	fields   []descField
	version  int
	hash     [16]byte
}

func (g *Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	special := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil {
			special[spec.Name()] = true
		}
	}

	// Components are plain structs. GONE declarations are already lowered by
	// this point, so scan the syntax tree and exclude entity/query/world names.
	structs := make(map[string]bool)
	structDecl := make(map[string]*syntax.TypeDecl)
	structFile := make(map[string]*syntax.File)
	for _, f := range ctx.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || td.Name == nil || special[td.Name.Value] {
				continue
			}
			if _, ok := td.Type.(*syntax.StructType); ok {
				structs[td.Name.Value] = true
				structDecl[td.Name.Value] = td
				structFile[td.Name.Value] = f
			}
		}
	}

	events := make(map[string]bool)
	for name, td := range structDecl {
		if isEventDecl(td) {
			events[name] = true
		}
	}

	ext := newImportedTypes(ctx.Imports, sink)
	supers := componentSupers(structDecl, structFile, ext.supersOf)
	ext.supers = supers
	hierarchy := gone.EntityHierarchy(ctx.Specs)
	entityNames := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil && spec.Kind == syntax.GoneEntity {
			entityNames[spec.Name()] = true
		}
	}

	componentNames := make(map[string]bool)
	var entities []*entityMeta
	descVars := make([]string, 0)
	byName := make(map[string]*entityMeta)
	owns := make(map[*entityMeta]ownEntity)
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneEntity {
			continue
		}
		em := &entityMeta{name: spec.Name(), spec: spec, info: hierarchy[spec]}
		em.abstract = em.info != nil && em.info.Abstract
		var own ownEntity
		if spec.Struct != nil {
			own.base, own.ext = checkEmbedded(spec, entityNames, ext, sink)
			em.rare = entityRare(spec, sink)
			for i, f := range spec.Struct.FieldList {
				if f == nil || f.Name == nil {
					continue
				}
				expr, key, pointer, ok := typeRef(f.Type, spec.File)
				if !ok {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s: unsupported type %s (use *Struct or *pkg.Struct)", em.name, f.Name.Value, syntax.String(f.Type))
					continue
				}
				component := structs[key]
				if strings.Contains(key, ".") {
					// Imported selector types are assumed to be components; local
					// names need a struct declaration in this package.
					component = true
				}
				if !component {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s is not a component (use *Struct)", em.name, f.Name.Value)
					continue
				}
				if !pointer {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s must be a pointer component", em.name, f.Name.Value)
					continue
				}
				if !strings.Contains(key, ".") {
					componentNames[key] = true
				}
				ext.fill(key)
				own.fields = append(own.fields, entityField{
					name:      f.Name.Value,
					expr:      expr,
					key:       key,
					pointer:   pointer,
					component: component,
					flags:     fieldFlagsAt(spec.Struct, i),
				})
			}
		}
		owns[em] = own
		entities = append(entities, em)
		byName[em.name] = em
	}
	// Flatten bases before subclasses; a cycle leaves the entity without a
	// base (Go reports the recursive type).
	flattened := make(map[*entityMeta]bool)
	var flatten func(em *entityMeta, visiting map[*entityMeta]bool)
	flatten = func(em *entityMeta, visiting map[*entityMeta]bool) {
		if flattened[em] {
			return
		}
		own := owns[em]
		base := byName[own.base]
		if own.ext != nil {
			base = own.ext // flattened when resolved
		}
		if base != nil && visiting[base] {
			sink.Errorf(em.spec.Pos(), "ecs: entity %s: inheritance cycle through %s (D35)", em.name, base.name)
			base = nil
		}
		if base != nil && !base.imported {
			visiting[em] = true
			flatten(base, visiting)
			delete(visiting, em)
		}
		flattenEntity(em, own, base, supers, sink)
		flattened[em] = true
		// The storage shape is decided from local syntax (HasStorageInterface):
		// an abstract field left by an imported base is not seen there.
		if !em.abstract && hasAbstractField(em) {
			for _, f := range em.fields {
				if f.abstract {
					sink.Errorf(em.spec.Pos(), "ecs: entity %s must override abstract field %s of its base of another package (D35)", em.name, f.name)
				}
			}
		}
	}
	pkgPath := ctx.PkgPath
	for _, em := range entities {
		flatten(em, map[*entityMeta]bool{})
		if !em.abstract {
			buildComponentStorage(em)
			pkg := pkgPath
			if pkg == "" && em.spec != nil {
				pkg = packageName(em.spec)
			}
			for i := range em.components {
				c := &em.components[i]
				if strings.Contains(c.key, ".") {
					c.fullName = c.key
				} else {
					c.fullName = pkg + "." + c.key
				}
			}
		}
	}

	// A world only validates and names its entities; lowering has already
	// turned the body into storage fields.
	var worldSpecs []*gone.Spec
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneWorld {
			continue
		}
		worldSpecs = append(worldSpecs, spec)
		seen := make(map[string]bool)
		for _, we := range spec.WorldEntities {
			key := we.Field
			if key == "" {
				key = we.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if we.Pkg != "" {
				// Imported entity: its storage type is generated by its own
				// package; the full type check validates the selector.
				continue
			}
			if events[we.Name] {
				continue
			}
			if byName[we.Name] == nil {
				sink.Errorf(we.Pos, "ecs: world %s lists unknown entity %s", spec.Name(), we.Type)
			} else if byName[we.Name].abstract {
				sink.Errorf(we.Pos, "ecs: world %s lists abstract entity %s; an abstract entity cannot be created (D35)", spec.Name(), we.Type)
			}
		}
	}

	var queries []*queryMeta
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneQuery {
			continue
		}
		fields := queryFields(spec, structs, sink)
		if len(fields) == 0 {
			continue
		}
		for _, f := range fields {
			if !strings.Contains(f.key, ".") {
				componentNames[f.key] = true
			}
		}
		queries = append(queries, &queryMeta{spec: spec, fields: fields})
	}

	var firstSpec *gone.Spec
	if len(entities) > 0 {
		firstSpec = entities[0].spec
	} else if len(queries) > 0 {
		firstSpec = queries[0].spec
	} else if len(worldSpecs) > 0 {
		firstSpec = worldSpecs[0]
	}
	var schema *schemaState
	if firstSpec != nil {
		schema = newSchemaState(stateDir(ctx, firstSpec.File), firstSpec.File)
	}

	// A component that embeds local components includes their structural
	// hashes, so a change in a base component bumps its subclasses (D35).
	hashMemo := make(map[string][16]byte)
	var componentHash func(name string, visiting map[string]bool) [16]byte
	var superHashes func(name string) map[string][16]byte
	superHashesV := func(name string, visiting map[string]bool) map[string][16]byte {
		var refs map[string][16]byte
		for _, r := range supers[name] {
			if structDecl[r.key] == nil || strings.Count(r.path, ".") != 1 {
				continue // imported, or not a direct embedding
			}
			if refs == nil {
				refs = make(map[string][16]byte)
			}
			refs[r.key] = componentHash(r.key, visiting)
		}
		return refs
	}
	componentHash = func(name string, visiting map[string]bool) [16]byte {
		if h, ok := hashMemo[name]; ok || visiting[name] {
			return h
		}
		visiting[name] = true
		defer delete(visiting, name)
		full := packageFullName(ctx, firstSpec) + "." + name
		h := combineHash(descriptorHash(full, kindComponent, componentDescFields(structDecl[name], structFile[name])), superHashesV(name, visiting))
		hashMemo[name] = h
		return h
	}
	superHashes = func(name string) map[string][16]byte {
		return superHashesV(name, map[string]bool{})
	}

	outputs, err := generateEvents(structDecl, structFile, events, sink)
	if err != nil {
		return nil, err
	}
	componentByName := make(map[string]*componentDesc)
	var componentTypeVars []string
	if len(componentNames) > 0 {
		names := make([]string, 0, len(componentNames))
		for name := range componentNames {
			names = append(names, name)
		}
		slices.Sort(names)

		outSpec := firstSpec
		alias, ok := gone.ImportAlias(outSpec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(outSpec.Pos(), "ecs: component descriptors: add import %q", runtimePath)
		} else {
			var b strings.Builder
			fmt.Fprintf(&b, "package %s\n\n", packageName(outSpec))
			line(outSpec.Pos(), &b)
			for _, name := range names {
				td := structDecl[name]
				if td == nil {
					continue
				}
				full := packageFullName(ctx, outSpec) + "." + name
				fields := componentDescFields(td, structFile[name])
				version, hash := schema.add(full, kindComponent, fields, superHashes(name))
				cd := &componentDesc{name: name, fullName: full, fields: fields, version: version, hash: hash}
				componentByName[name] = cd
				b.WriteString(renderDesc(alias, "_"+name+"Desc", full, "KindComponent", version, fields, ""))
				descVars = append(descVars, "_"+name+"Desc")
				// The component's type id for task barriers (D54):
				// task.Read(X_Type.Id), task.ReadType(X_Type).
				fmt.Fprintf(&b, "var %s_Type = &%s.TypeId{Name: %q, Version: %d}\n\n", name, alias, full, version)
				componentTypeVars = append(componentTypeVars, name+"_Type")
			}
			decls, err := gone.ParseGenerated(b.String())
			if err != nil {
				return nil, fmt.Errorf("ecs: generated component descriptors: %w", err)
			}
			outputs = append(outputs, gone.Output{File: outSpec.File, Decls: decls})
		}
	}

	// DTOs of the local components (D39): what a save writes of them.
	dtos := localDtos(structDecl, structFile, ext, sink)
	dtoOutputs, err := generateDtos(dtos, structDecl, structFile)
	if err != nil {
		return nil, err
	}
	outputs = append(outputs, dtoOutputs...)

	for _, em := range entities {
		if em.spec.File == nil {
			sink.Errorf(em.spec.Pos(), "ecs: entity %q has no source file", em.name)
			continue
		}
		if !em.abstract {
			resolveSaved(em, dtos, ext, sink)
		}
		alias, ok := gone.ImportAlias(em.spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(em.spec.Pos(), "ecs: entity %s: add import %q", em.name, runtimePath)
			continue
		}
		if em.abstract {
			decls, err := gone.ParseGenerated(renderAbstract(em, alias))
			if err != nil {
				return nil, fmt.Errorf("ecs: generated abstract entity %s: %w", em.name, err)
			}
			outputs = append(outputs, gone.Output{File: em.spec.File, Decls: decls})
			continue
		}
		refs := make(map[string][16]byte)
		for _, f := range em.fields {
			if f.component && !strings.Contains(f.key, ".") {
				if cd := componentByName[f.key]; cd != nil {
					refs[f.name] = cd.hash
				}
			}
		}
		full := fullTypeName(ctx, em)
		version, _ := schema.add(full, kindArchetype, entityDescFields(em), refs)
		descVars = append(descVars, "_"+em.name+"Desc")
		decls, err := gone.ParseGenerated(renderStorage(em, alias, full, version, supers))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated storage for %s: %w", em.name, err)
		}
		outputs = append(outputs, gone.Output{File: em.spec.File, Decls: decls})
	}

	for _, qm := range queries {
		spec, fields := qm.spec, qm.fields
		if spec.File == nil {
			sink.Errorf(spec.Pos(), "ecs: query %q has no source file", spec.Name())
			continue
		}
		alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(spec.Pos(), "ecs: query %s: add import %q", spec.Name(), runtimePath)
			continue
		}
		refs := make(map[string][16]byte)
		for _, f := range fields {
			if !strings.Contains(f.key, ".") {
				if cd := componentByName[f.key]; cd != nil {
					refs[f.name] = cd.hash
				}
			}
		}
		full := typeFullName(ctx, spec)
		version, _ := schema.add(full, kindQuery, queryDescFields(fields), refs)
		src, ok := renderQuery(spec, fields, entities, alias, full, version, supers, sink)
		if !ok {
			continue
		}
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("ecs: generated query %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
		descVars = append(descVars, "_"+spec.Name()+"Desc")
	}

	// RegisterWorld registers the package's types and assigns the ids of its
	// worlds. A package whose worlds hold only imported entities has no types
	// of its own but still needs the world ids.
	var regSpec *gone.Spec
	if len(entities) > 0 {
		regSpec = entities[0].spec
	} else if len(componentTypeVars) > 0 {
		regSpec = firstSpec
	} else {
		for _, ws := range worldSpecs {
			if ws.File != nil {
				regSpec = ws
				break
			}
		}
	}
	if regSpec != nil {
		alias, ok := gone.ImportAlias(regSpec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(regSpec.Pos(), "ecs: %s: add import %q", regSpec.Name(), runtimePath)
			return outputs, nil
		}
		pkgPath := ctx.PkgPath
		if pkgPath == "" {
			pkgPath = packageName(regSpec)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "package %s\n\n", packageName(regSpec))
		line(regSpec.Pos(), &b)
		fmt.Fprintf(&b, "var EcsPackage *%s.Package\n\n", alias)
		b.WriteString("func RegisterWorld() {\n")
		fmt.Fprintf(&b, "\tEcsPackage = %s.RegisterPackage(%q, []*%s.TypeId{\n", alias, pkgPath, alias)
		for _, em := range entities {
			if !em.abstract {
				fmt.Fprintf(&b, "\t\t&_%sType,\n", em.name)
			}
		}
		fmt.Fprintf(&b, "\t}, []*%s.TypeDesc{\n", alias)
		for _, d := range descVars {
			fmt.Fprintf(&b, "\t\t%s,\n", d)
		}
		b.WriteString("\t})\n")
		// Every world gets a storage of every concrete entity, declared or
		// not (MakeImplicitStorages): the factories make the undeclared ones.
		for _, em := range entities {
			if !em.abstract {
				st := gone.StorageTypeName(em.name)
				fmt.Fprintf(&b, "\t%s.RegisterStorageFactory(&_%sType, func() %s.WorldStorage { return New%s() })\n", alias, em.name, alias, st)
			}
		}
		if len(componentTypeVars) > 0 {
			fmt.Fprintf(&b, "\t%s.RegisterComponents(EcsPackage, []*%s.TypeId{\n", alias, alias)
			for _, v := range componentTypeVars {
				fmt.Fprintf(&b, "\t\t%s,\n", v)
			}
			b.WriteString("\t})\n")
		}
		for _, ws := range worldSpecs {
			if ws.File == nil {
				continue
			}
			if _, ok := gone.ImportAlias(ws.File, runtimePath, runtimeName); !ok {
				continue
			}
			fmt.Fprintf(&b, "\t_%sId = %s.RegisterWorld(%q)\n", ws.Name(), alias, pkgPath+"."+ws.Name())
		}
		b.WriteString("}\n\n")
		b.WriteString("func init() { RegisterWorld() }\n")
		decls, err := gone.ParseGenerated(b.String())
		if err != nil {
			return nil, fmt.Errorf("ecs: generated RegisterWorld: %w", err)
		}
		outputs = append(outputs, gone.Output{File: regSpec.File, Decls: decls})
	}

	for _, spec := range worldSpecs {
		if spec.File == nil {
			continue
		}
		alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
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
			return nil, fmt.Errorf("ecs: generated world save for %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}

	// Accessors for component fields tagged ecs:"a" (D38). They are emitted
	// after the storages so the dump reads entities first.
	outputs = append(outputs, g.generateAs(ctx, entities, queries, structDecl, structFile, byName, ext, sink)...)
	// Refs to saved entities in components that are not saved are cleared
	// after Load by the game (D38/D39).
	outputs = append(outputs, g.generateClearSaveRefs(ctx, entities, queries, structDecl, structFile, byName, ext, sink)...)
	// Every id of world data is rewritten in place when Save packs the
	// worlds (D60).
	outputs = append(outputs, g.generateRemapIds(ctx, entities, structDecl, structFile, dtos, events, ext, sink)...)

	// A dump build must not touch the source tree: the schema manifest and
	// the package meta are normal-build artifacts. Neither may a build with
	// declarations go build does not see (DF2): from _test.go files or an
	// external p_test package, it would overwrite the manifest of the
	// package proper. It still reads the manifest, so the package's own
	// types keep their versions. Nor may a package outside the main modules
	// (ReadOnly): the module cache and vendor/ are not the user's to change,
	// and go mod verify would fail.
	if !ctx.DumpOnly && !ctx.Test && !ctx.ReadOnly {
		if schema != nil {
			schema.write()
		}
		writePackageMeta(ctx, firstSpec, entities, queries, worldSpecs, supers)
	}

	return outputs, nil
}

type descField struct {
	name  string
	typ   string
	flags uint32
}

const (
	flagA uint32 = 1 << iota
	flagDto
	flagSave
	flagVirtual
	flagAbstract
	flagTransient
	flagReference
	flagOptional
	flagAbsent
	flagSelf
	flagRef
)

func fieldFlagsAt(st *syntax.StructType, i int) uint32 {
	flags, _ := fieldTagAt(st, i)
	return flags
}

// fieldTagAt returns the flags and the a:"Name" alias of field i.
func fieldTagAt(st *syntax.StructType, i int) (flags uint32, alias string) {
	if st == nil || i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
		return 0, ""
	}
	return parseFieldTag(st.TagList[i].Value)
}

func parseFieldFlags(lit string) uint32 {
	flags, _ := parseFieldTag(lit)
	return flags
}

func parseFieldTag(lit string) (uint32, string) {
	value, err := strconv.Unquote(lit)
	if err != nil {
		return 0, ""
	}
	tag := reflect.StructTag(value).Get("ecs")
	if tag == "" {
		return 0, ""
	}
	var flags uint32
	var alias string
	for _, part := range strings.Split(tag, ",") {
		name := strings.TrimSpace(part)
		val := ""
		if i := strings.IndexByte(name, ':'); i >= 0 {
			val = strings.TrimSpace(name[i+1:])
			name = strings.TrimSpace(name[:i])
		}
		switch name {
		case "a":
			flags |= flagA
			if val != "" {
				alias = val
			}
		case "dto":
			flags |= flagDto
		case "save":
			flags |= flagSave
		case "virtual":
			flags |= flagVirtual
		case "abstract":
			flags |= flagAbstract
		case "transient":
			flags |= flagTransient
		case "reference":
			flags |= flagReference
		case "optional":
			flags |= flagOptional
		case "absent":
			flags |= flagAbsent
		case "self":
			flags |= flagSelf
		case "ref":
			flags |= flagRef
		}
	}
	return flags, alias
}

func fieldTypeString(expr string, pointer bool) string {
	if pointer {
		return "*" + expr
	}
	return expr
}

func entityDescFields(em *entityMeta) []descField {
	fields := make([]descField, 0, len(em.fields))
	for _, f := range em.fields {
		fields = append(fields, descField{name: f.name, typ: fieldTypeString(f.expr, f.pointer), flags: f.flags})
	}
	return fields
}

func queryDescFields(fields []queryField) []descField {
	out := make([]descField, 0, len(fields))
	for _, f := range fields {
		out = append(out, descField{name: f.name, typ: fieldTypeString(f.expr, f.pointer), flags: f.flags})
	}
	return out
}

func renderDesc(alias, varName, fullName, kind string, version int, fields []descField, base string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = &%s.TypeDesc{\n", varName, alias)
	fmt.Fprintf(&b, "\tName: %q,\n", fullName)
	fmt.Fprintf(&b, "\tKind: %s.%s,\n", alias, kind)
	fmt.Fprintf(&b, "\tVersion: %d,\n\tFields: []%s.FieldDesc{\n", version, alias)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t{Name: %q, Type: %q, Flags: %d},\n", f.name, f.typ, f.flags)
	}
	b.WriteString("\t},\n")
	if base != "" {
		fmt.Fprintf(&b, "\tBase: %q,\n", base)
	}
	b.WriteString("}\n\n")
	return b.String()
}

// baseFullName is the qualified name of em's base entity, "" without one.
// The base is in the same package (D35), so it shares the package prefix of
// fullName.
func baseFullName(em *entityMeta, fullName string) string {
	if len(em.chain) == 0 {
		return ""
	}
	if base := em.chain[0].meta; base.imported {
		return base.pkgPath + "." + base.name
	}
	return strings.TrimSuffix(fullName, em.name) + em.chain[0].meta.name
}

func renderStorage(em *entityMeta, alias, fullName string, version int, supers map[string][]superRef) string {
	name := em.name
	storage := gone.StorageTypeName(name)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	line(em.spec.Pos(), &b)

	fmt.Fprintf(&b, "var _%sType = %s.TypeId{Name: %q, Version: %d}\n\n", name, alias, fullName, version)
	// The exported type id, for task barriers (D54): task.Read(X_Type.Id).
	fmt.Fprintf(&b, "var %s_Type = &_%sType\n\n", name, name)

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindArchetype", version, entityDescFields(em), baseFullName(em, fullName)))

	fmt.Fprintf(&b, "func (s *%s) EcsDesc() *%s.TypeDesc {\n\treturn _%sDesc\n}\n\n", storage, alias, name)

	fmt.Fprintf(&b, "func (e %s) EcsFields() []any {\n", name)
	if len(em.fields) == 0 {
		b.WriteString("\treturn nil\n}\n\n")
	} else {
		b.WriteString("\treturn []any{")
		for i, f := range em.fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("e." + f.name)
		}
		b.WriteString("}\n}\n\n")
	}

	fmt.Fprintf(&b, "type %s struct {\n\t*%s.BaseStorage\n\tworld %s.WorldT\n", storage, alias, alias)
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t%s %s.ComponentStorage[%s]\n", c.field, alias, c.expr)
	}
	b.WriteString("}\n\n")

	// Storages are created up front: by New<World>() through SetWorld, or by
	// New<X>Storage() for a storage outside any world. Make, Enum, Save and
	// the rest rely on BaseStorage being there; a zero storage that no
	// constructor touched is not usable.
	fmt.Fprintf(&b, "func New%s() *%s {\n\ts := &%s{}\n\ts.initBase()\n\treturn s\n}\n\n", storage, storage, storage)

	fmt.Fprintf(&b, "func (s *%s) initBase() {\n", storage)
	fmt.Fprintf(&b, "\tif _%sType.Id == 0 {\n", name)
	b.WriteString("\t\tRegisterWorld()\n\t}\n")
	fmt.Fprintf(&b, "\tif s.BaseStorage == nil {\n")
	fmt.Fprintf(&b, "\t\tb := %s.MakeBaseStorageWorld(_%sType.Id, s.world)\n", alias, name)
	b.WriteString("\t\ts.BaseStorage = &b\n")
	// No registration here: New<X>Storage() makes a storage outside any
	// world, and registering it under world 0 would take over the binding of
	// the real world 0 (store-less refs would resolve into it). A world binds
	// its storages through SetWorld, once, on creation: RegisterStorage goes
	// through sync.Map and allocates, so it must stay off the Make path.
	// A rare entity (D41) gets pages sized for its expected count, set
	// before any component is reserved.
	if em.rare > 0 {
		for _, c := range em.components {
			fmt.Fprintf(&b, "\t\ts.%s.SetRare(%d)\n", c.field, em.rare)
		}
	}
	b.WriteString("\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) TypeName() string {\n\treturn _%sType.Name\n}\n\n", storage, name)
	fmt.Fprintf(&b, "func (s *%s) SetWorld(world %s.WorldT) {\n", storage, alias)
	// Moving a bound storage to another world drops its old binding (a
	// tombstone, D48); for a storage that was never bound it does nothing.
	// RegisterStorage hands a new instance of a destroyed world the id state
	// of the old one, so refs into the old instance stay stale.
	b.WriteString("\tif s.BaseStorage != nil && s.world != world {\n")
	fmt.Fprintf(&b, "\t\t%s.UnregisterStorage(s.world, s.TypeId(), s)\n\t}\n", alias)
	b.WriteString("\ts.world = world\n")
	b.WriteString("\ts.initBase()\n")
	b.WriteString("\ts.BaseStorage.SetWorld(world)\n")
	fmt.Fprintf(&b, "\t%s.RegisterStorage(world, s)\n}\n\n", alias)
	fmt.Fprintf(&b, "func (s *%s) Version() int {\n\treturn _%sDesc.Version\n}\n\n", storage, name)
	var comps []string
	for _, c := range em.components {
		if c.save {
			comps = append(comps, strconv.Quote(c.fullName))
		}
	}
	fmt.Fprintf(&b, "func (s *%s) EcsSaveStorage() %s.SaveStorage {\n", storage, alias)
	fmt.Fprintf(&b, "\treturn %s.SaveStorage{Name: s.TypeName(), Version: s.Version(), Hash: s.EcsDesc().Fingerprint(), Components: []string{%s}}\n}\n\n", alias, strings.Join(comps, ", "))
	fmt.Fprintf(&b, "func (s *%s) ClearAll() {\n\ts.Reset()\n}\n\n", storage)

	fmt.Fprintf(&b, "func (s *%s) Make(size ...int) %s {\n", storage, name)
	b.WriteString("\tif len(size) > 1 {\n")
	fmt.Fprintf(&b, "\t\tpanic(\"ecs: %s.Make: at most one block size\")\n", name)
	b.WriteString("\t}\n")
	b.WriteString("\tif len(size) == 1 {\n")
	b.WriteString("\t\tn := size[0]\n")
	b.WriteString("\t\tif n <= 0 {\n")
	fmt.Fprintf(&b, "\t\t\tpanic(\"ecs: %s.Make: block size must be positive\")\n", name)
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tblock := s.ForgeBlock(n)\n")
	if len(em.components) > 0 {
		// A block gets a page of its own in every column (D63).
		b.WriteString("\t\tloc := s.Loc(block)\n")
		for _, c := range em.components {
			fmt.Fprintf(&b, "\t\ts.%s.NewBlock(loc)\n", c.field)
		}
	}
	b.WriteString("\t\treturn s.entityAt(block)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tid := s.ForgeId()\n")
	if len(em.components) > 0 {
		b.WriteString("\tloc := s.Loc(id)\n")
		for _, c := range em.components {
			fmt.Fprintf(&b, "\ts.%s.ReserveAt(loc)\n", c.field)
			fmt.Fprintf(&b, "\t*s.%s.At(loc) = *new(%s)\n", c.field, c.expr)
		}
	}
	b.WriteString("\treturn s.entityAt(id)\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) entityAt(id %s.Id) %s {\n", storage, alias, name)
	b.WriteString("\te := " + name + "{}\n\te.Id = id\n")
	if len(em.components) > 0 {
		b.WriteString("\tloc := s.Loc(id)\n")
		for _, f := range em.fields {
			if f.component && f.pointer {
				fmt.Fprintf(&b, "\te.%s = s.%s.At(loc)\n", f.name, f.storage)
			}
		}
	}
	renderBaseAssignments(&b, em, supers)
	b.WriteString("\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Enum() func(yield func(%s) bool) {\n", storage, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)
	b.WriteString("\t\tfor id := range s.EntityIds() {\n")
	b.WriteString("\t\t\tif !yield(s.entityAt(id)) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Len() int {\n", storage)
	b.WriteString("\treturn int(s.EntitiesCount())\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Each(fn func(%s)) {\n", storage, name)
	b.WriteString("\tfor e := range s.Enum() {\n\t\tfn(e)\n\t}\n}\n\n")

	renderStorageInterface(&b, em, alias)
	renderRef(&b, em, alias)
	renderStorageAs(&b, em, alias)

	fmt.Fprintf(&b, "func (s *%s) load(id %s.Id) (%s, bool) {\n", storage, alias, name)
	b.WriteString("\tif !s.BaseStorage.IsCurrent(id) {\n")
	b.WriteString("\t\treturn " + name + "{}, false\n\t}\n")
	b.WriteString("\treturn s.entityAt(id), true\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) release(id %s.Id) bool {\n", storage, alias)
	// FreeEntity frees an ordinary entity or, given the first id of a block,
	// the whole block. A stale id or another block member frees nothing.
	// The Loc is taken first: a freed block gives its page back (D63).
	if len(em.components) > 0 {
		b.WriteString("\tloc := s.Loc(id)\n")
	}
	b.WriteString("\tif s.BaseStorage.FreeEntity(id) == 0 {\n\t\treturn false\n\t}\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.FreeAt(loc)\n", c.field)
	}
	b.WriteString("\treturn true\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Free(e %s) bool {\n", storage, name)
	b.WriteString("\treturn s.release(e.Id)\n}\n\n")

	// A storage saved on its own is packed first, as ecs.Save packs: a load
	// expects the dense form (D60).
	fmt.Fprintf(&b, "func (s *%s) Save(w %s.Encoder) error {\n", storage, alias)
	fmt.Fprintf(&b, "\t%s.PackWorlds()\n", alias)
	b.WriteString("\treturn s.SaveFiltered(w, nil)\n}\n\n")

	// EcsCompact moves the components to their packed slots (PackWorlds):
	// new slot j gets old slot perm[j].
	fmt.Fprintf(&b, "func (s *%s) EcsCompact(perm []int) {\n", storage)
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t%s.CompactColumn(&s.%s, perm)\n", alias, c.field)
	}
	b.WriteString("}\n\n")

	// SaveFiltered writes the storage, packed already, in the dense form of
	// a save (D61): its ids and the ids inside components go through filter,
	// which numbers them without holes, drops refs to worlds that are not
	// saved and copies what it changes; a nil filter keeps every world.
	fmt.Fprintf(&b, "func (s *%s) SaveFiltered(w %s.Encoder, filter *%s.SaveFilter) error {\n", storage, alias, alias)
	b.WriteString("\tids := make([]" + alias + ".Id, 0, s.Len())\n")
	b.WriteString("\tfor id := range s.EntityIds() {\n\t\tids = append(ids, id)\n\t}\n")
	// ids stay the live ones (components are read through them); the save
	// gets their dense form.
	b.WriteString("\tsaved := make([]" + alias + ".Id, len(ids))\n")
	b.WriteString("\tfor j, id := range ids {\n\t\tsaved[j] = filter.Id(id)\n\t}\n")
	b.WriteString("\tif err := w.Encode(saved); err != nil {\n\t\treturn err\n\t}\n")
	// The block layout (format 4): the tail of saved holds the members of
	// these blocks, so a load restores them as blocks.
	b.WriteString("\tif err := w.Encode(s.SavedBlocks()); err != nil {\n\t\treturn err\n\t}\n")
	// Only ecs:"save" components are written, each as a slice of its DTO
	// (D39); the others are zero after a load.
	hasSaved := false
	for i, c := range em.components {
		if !c.save {
			continue
		}
		hasSaved = true
		fmt.Fprintf(&b, "\tvals%d := make([]%s, len(ids))\n", i, c.dto)
		fmt.Fprintf(&b, "\tfor j, id := range ids {\n\t\tvals%d[j] = s.%s.At(s.Loc(id)).Dto()\n\t}\n", i, c.field)
		fmt.Fprintf(&b, "\t%s.FilterSaved(vals%d, filter)\n", alias, i)
		fmt.Fprintf(&b, "\tif err := w.Encode(vals%d); err != nil {\n\t\treturn err\n\t}\n", i)
	}
	b.WriteString("\treturn nil\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Load(w %s.Decoder) error {\n", storage, alias)
	b.WriteString("\treturn s.LoadRemap(w, nil)\n}\n\n")

	// LoadRemap reads what Save wrote and replaces the storage with it.
	fmt.Fprintf(&b, "func (s *%s) LoadRemap(w %s.Decoder, remap *%s.IdRemap) error {\n", storage, alias, alias)
	b.WriteString("\tcommit, err := s.EcsLoadPrepare(w, remap)\n")
	b.WriteString("\tif err != nil {\n\t\treturn err\n\t}\n")
	b.WriteString("\tcommit()\n\treturn nil\n}\n\n")

	// EcsLoadPrepare reads what Save wrote without changing the storage and
	// returns the function that puts it in (DF6): ecs.Load reads every
	// storage first, so a broken save leaves the worlds as they were. Ids of
	// the storage itself, blocks included, are rebound to it by
	// PrepareRestore, with new numbers (a load reissues ids, D61), and the
	// mapping from the saved ids is added to remap. Ids inside components
	// (refs to other entities) are translated with remap when the load
	// commits: by then every storage of the save has added its mapping.
	fmt.Fprintf(&b, "func (s *%s) EcsLoadPrepare(w %s.Decoder, remap *%s.IdRemap) (func(), error) {\n", storage, alias, alias)
	fmt.Fprintf(&b, "\treturn s.EcsLoadPrepareNamed(w, remap, %s.SaveStorage{})\n}\n\n", alias)
	fmt.Fprintf(&b, "func (s *%s) EcsLoadPrepareNamed(w %s.Decoder, remap *%s.IdRemap, saved %s.SaveStorage) (func(), error) {\n", storage, alias, alias, alias)
	b.WriteString("\tremap = remap.OrLocal()\n")
	b.WriteString("\tvar ids []" + alias + ".Id\n")
	b.WriteString("\tif err := w.Decode(&ids); err != nil {\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\tvar blocks []int\n")
	b.WriteString("\tif err := w.Decode(&blocks); err != nil {\n\t\treturn nil, err\n\t}\n")
	// decode renders the DTO read of one saved component. The slices are
	// read in the save's component order, so an unknown (removed) section
	// can be skipped at the right position.
	decode := func(indent string, i int, c componentMeta) string {
		var d strings.Builder
		fmt.Fprintf(&d, "%sif err := %s.DecodeMigrated(w, %q, &vals%d); err != nil {\n", indent, alias, c.fullName, i)
		fmt.Fprintf(&d, "%s\treturn nil, err\n%s}\n", indent, indent)
		fmt.Fprintf(&d, "%sif len(vals%d) != len(ids) {\n%s\treturn nil, %s.ErrInvalidSave\n%s}\n", indent, i, indent, alias, indent)
		return d.String()
	}
	if hasSaved {
		b.WriteString("\tall := len(saved.Components) == 0\n")
	}
	for i, c := range em.components {
		if c.save {
			fmt.Fprintf(&b, "\tvar vals%d []%s\n", i, c.dto)
		}
	}
	if hasSaved {
		b.WriteString("\tif all {\n")
		for i, c := range em.components {
			if c.save {
				b.WriteString(decode("\t\t", i, c))
			}
		}
		b.WriteString("\t} else {\n")
		for i, c := range em.components {
			if c.save {
				fmt.Fprintf(&b, "\t\tpresent%d := false\n", i)
			}
		}
		b.WriteString("\t\tfor _, name := range saved.Components {\n\t\t\tswitch name {\n")
		for i, c := range em.components {
			if !c.save {
				continue
			}
			fmt.Fprintf(&b, "\t\t\tcase %q:\n\t\t\t\tpresent%d = true\n", c.fullName, i)
			b.WriteString(decode("\t\t\t\t", i, c))
		}
		b.WriteString("\t\t\tdefault:\n\t\t\t\tif err := " + alias + ".SkipMigrated(w, name); err != nil {\n\t\t\t\t\treturn nil, err\n\t\t\t\t}\n\t\t\t}\n\t\t}\n")
		for i, c := range em.components {
			if !c.save {
				continue
			}
			fmt.Fprintf(&b, "\t\tif !present%d {\n\t\t\tvals%d = make([]%s, len(ids))\n\t\t}\n", i, i, c.dto)
		}
		b.WriteString("\t}\n")
	}
	b.WriteString("\trestored, err := s.BaseStorage.PrepareRestore(ids, blocks, remap)\n")
	b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
	b.WriteString("\treturn func() {\n")
	for i, c := range em.components {
		if c.save {
			fmt.Fprintf(&b, "\t\t%s.RemapLoaded(vals%d, remap)\n", alias, i)
		}
	}
	b.WriteString("\t\ts.Reset()\n")
	b.WriteString("\t\ts.BaseStorage.CommitRestore(restored)\n")
	if len(em.components) > 0 {
		if hasSaved {
			b.WriteString("\t\tfor i, id := range ids {\n")
		} else {
			b.WriteString("\t\tfor _, id := range ids {\n")
		}
		b.WriteString("\t\t\tloc := s.Loc(id)\n")
		for i, c := range em.components {
			fmt.Fprintf(&b, "\t\t\ts.%s.ReserveAt(loc)\n", c.field)
			if c.save {
				fmt.Fprintf(&b, "\t\t\ts.%s.At(loc).FromDto(vals%d[i])\n", c.field, i)
			}
		}
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t}, nil\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Reset() {\n", storage)
	b.WriteString("\ts.FreeAll()\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.Clear()\n", c.field)
	}
	b.WriteString("}\n\n")

	return b.String()
}

type queryMatch struct {
	entity *entityMeta
	fields []string // entity field per query field
	exprs  []string // row value per query field: e.F or &e.F.Path
}

// matchQuery finds the entities a query applies to. A query field takes the
// entity column of the same component, or else the only column whose
// component embeds it (D35): the row then points into the embedded part.
// Two embedding columns and no exact one are ambiguous.
func matchQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, supers map[string][]superRef, sink gone.Sink) []queryMatch {
	var matches []queryMatch
	for _, em := range entities {
		if em.abstract {
			continue
		}
		m := queryMatch{entity: em, fields: make([]string, len(fields)), exprs: make([]string, len(fields))}
		ok := true
		for i, qf := range fields {
			found, expr := "", ""
			var sub []string
			for _, ef := range em.fields {
				if !ef.component || ef.abstract || ef.pointer != qf.pointer {
					continue
				}
				if ef.key == qf.key {
					found, expr = ef.name, "e."+ef.name
					break
				}
				if path, isSub := superPath(supers, ef.key, qf.key); isSub && qf.pointer {
					sub = append(sub, ef.name)
					if found == "" {
						found, expr = ef.name, "&e."+ef.name+path
					}
				}
			}
			if expr != "" && expr[0] == '&' && len(sub) > 1 {
				sink.Errorf(spec.Pos(), "ecs: query %s field %s: entity %s has several fields embedding %s (%s) (D35)", spec.Name(), qf.name, em.name, fieldTypeString(qf.expr, qf.pointer), strings.Join(sub, ", "))
				ok = false
				break
			}
			if found == "" {
				ok = false
				break
			}
			m.fields[i], m.exprs[i] = found, expr
		}
		if ok {
			matches = append(matches, m)
		}
	}
	return matches
}

func renderQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, alias, fullName string, version int, supers map[string][]superRef, sink gone.Sink) (string, bool) {
	name := spec.Name()
	matches := matchQuery(spec, fields, entities, supers, sink)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindQuery", version, queryDescFields(fields), ""))

	fmt.Fprintf(&b, "func (q %s) EcsDesc() *%s.TypeDesc {\n\treturn _%sDesc\n}\n\n", name, alias, name)

	fmt.Fprintf(&b, "func (q %s) EcsFields() []any {\n", name)
	if len(fields) == 0 {
		b.WriteString("\treturn nil\n}\n\n")
	} else {
		b.WriteString("\treturn []any{")
		for i, f := range fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("q." + f.name)
		}
		b.WriteString("}\n}\n\n")
	}

	params := make([]string, len(matches))
	for i, m := range matches {
		params[i] = fmt.Sprintf("s%d *%s", i, gone.StorageTypeName(m.entity.name))
	}
	line(spec.Pos(), &b)
	fmt.Fprintf(&b, "func Each%s(%s) %s.Seq[%s] {\n", name, strings.Join(params, ", "), alias, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)

	for i, m := range matches {
		line(spec.Pos(), &b)
		fmt.Fprintf(&b, "\t\tif s%d != nil {\n", i)
		fmt.Fprintf(&b, "\t\t\tfor e := range s%d.Enum() {\n", i)

		var conds []string
		for j, qf := range fields {
			if qf.pointer {
				conds = append(conds, fmt.Sprintf("e.%s == nil", m.fields[j]))
			}
		}
		if len(conds) > 0 {
			fmt.Fprintf(&b, "\t\t\t\tif !(%s) {\n", strings.Join(conds, " || "))
		}

		fmt.Fprintf(&b, "\t\t\t\t\tif !yield(%s{\n", name)
		fmt.Fprintf(&b, "\t\t\t\t\t\tQuery: %s.Query{Id: e.Id},\n", alias)
		for j, qf := range fields {
			fmt.Fprintf(&b, "\t\t\t\t\t\t%s: %s,\n", qf.name, m.exprs[j])
		}
		b.WriteString("\t\t\t\t\t}) {\n\t\t\t\t\t\treturn\n\t\t\t\t\t}\n")
		if len(conds) > 0 {
			b.WriteString("\t\t\t\t}\n")
		}
		b.WriteString("\t\t\t}\n\t\t}\n")
	}

	b.WriteString("\t}\n}\n\n")
	return b.String(), true
}

func queryFields(spec *gone.Spec, structs map[string]bool, sink gone.Sink) []queryField {
	if spec == nil || spec.Struct == nil {
		return nil
	}
	var fields []queryField
	for i, f := range spec.Struct.FieldList {
		if f == nil || f.Name == nil {
			continue
		}
		expr, key, pointer, ok := typeRef(f.Type, spec.File)
		if !ok {
			sink.Errorf(f.Pos(), "ecs: query %s field %s: unsupported type %s (use *Struct or *pkg.Struct)", spec.Name(), f.Name.Value, syntax.String(f.Type))
			continue
		}
		if _, local := structs[key]; !local && !strings.Contains(key, ".") {
			sink.Errorf(f.Pos(), "ecs: query %s field %s is not a component", spec.Name(), f.Name.Value)
			continue
		}
		if fieldFlagsAt(spec.Struct, i)&(flagVirtual|flagAbstract) != 0 {
			sink.Errorf(f.Pos(), "ecs: query %s field %s: virtual and abstract apply to entity fields, not to queries (D35)", spec.Name(), f.Name.Value)
			continue
		}
		fields = append(fields, queryField{name: f.Name.Value, expr: expr, key: key, pointer: pointer, flags: fieldFlagsAt(spec.Struct, i)})
	}
	return fields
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
	if file == nil {
		return alias + "." + name
	}
	for _, d := range file.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if imp.LocalPkgName != nil {
			if imp.LocalPkgName.Value == alias {
				return p + "." + name
			}
			continue
		}
		if path.Base(p) == alias {
			return p + "." + name
		}
	}
	return alias + "." + name
}

func buildComponentStorage(em *entityMeta) {
	byKey := make(map[string]string)
	used := make(map[string]bool)
	for i := range em.fields {
		f := &em.fields[i]
		if !f.component {
			continue
		}
		if field, ok := byKey[f.key]; ok {
			f.storage = field
			continue
		}
		base := "comp" + upperCamel(lastTypeName(f.expr))
		field := base
		for n := 2; used[field]; n++ {
			field = base + fmt.Sprint(n)
		}
		used[field] = true
		byKey[f.key] = field
		f.storage = field
		em.components = append(em.components, componentMeta{
			field:    field,
			expr:     f.expr,
			typeName: lastTypeName(f.expr),
			key:      f.key,
		})
	}
	// Two fields of one component type share a column: it is saved if
	// either of them is ecs:"save".
	for _, f := range em.fields {
		if !f.component || !f.save {
			continue
		}
		for i := range em.components {
			if em.components[i].field == f.storage {
				em.components[i].save = true
			}
		}
	}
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

func fullTypeName(ctx *gone.Context, em *entityMeta) string {
	pkg := ""
	if ctx != nil {
		pkg = ctx.PkgPath
	}
	if pkg == "" {
		pkg = packageName(em.spec)
	}
	return pkg + "." + em.name
}

type worldSaveField struct {
	field    string
	typeName string // full type name of the storage, as SaveStorage.Name
	event    bool   // an event queue: no world id, not saved
}

func renderWorldSave(spec *gone.Spec, fields []worldSaveField, alias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)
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
	for _, f := range fields {
		fmt.Fprintf(&b, "\tw.%s.SetWorld(_%sId)\n", f.field, spec.Name())
	}
	// A storage of every other registered entity type, so an entity of
	// any type (one gog makes for a member, say) can live in the world.
	// Storages are registered here, once, never on the Make path.
	fmt.Fprintf(&b, "\t%s.MakeImplicitStorages(_%sId", alias, spec.Name())
	for _, f := range fields {
		fmt.Fprintf(&b, ", w.%s.TypeId()", f.field)
	}
	b.WriteString(")\n")
	b.WriteString("\treturn w\n}\n\n")

	name := spec.Name()
	fmt.Fprintf(&b, "func (w *%s) Destroy() {\n", name)
	fmt.Fprintf(&b, "\tif !%s.ReleaseWorld(_%sId, w) {\n\t\treturn\n\t}\n", alias, name)
	for _, f := range fields {
		fmt.Fprintf(&b, "\tw.%s.Reset()\n", f.field)
		fmt.Fprintf(&b, "\t%s.UnregisterStorage(_%sId, w.%s.TypeId(), &w.%s)\n", alias, name, f.field, f.field)
	}
	fmt.Fprintf(&b, "\t%s.DestroyImplicitStorages(_%sId)\n", alias, name)
	for _, f := range events {
		fmt.Fprintf(&b, "\tw.%s.Reset()\n", f.field)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (w *%s) EcsWorldId() %s.WorldT {\n\treturn _%sId\n}\n\n", name, alias, name)

	fmt.Fprintf(&b, "func (w *%s) EcsStorages() []%s.SaveStorage {\n", name, alias)
	b.WriteString("\tstorages := []" + alias + ".SaveStorage{\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\tw.%s.EcsSaveStorage(),\n", f.field)
	}
	b.WriteString("\t}\n")
	// The implicit storages follow the declared ones, by type name.
	fmt.Fprintf(&b, "\tfor _, s := range %s.ImplicitStorages(_%sId) {\n", alias, name)
	b.WriteString("\t\tstorages = append(storages, s.EcsSaveStorage())\n\t}\n")
	b.WriteString("\treturn storages\n}\n\n")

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
	fmt.Fprintf(&b, "\tfor _, s := range %s.ImplicitStorages(_%sId) {\n", alias, name)
	b.WriteString("\t\tif err := s.SaveFiltered(enc, filter); err != nil {\n\t\t\treturn err\n\t\t}\n\t}\n")
	b.WriteString("\treturn nil\n}\n\n")

	// EcsLoad reads the storage sections named in the save. A storage added
	// to the world after the save has no section and is reset; a saved
	// storage missing from the world is an invalid save (DF4). Nothing is
	// changed before the returned function is called (DF6).
	fmt.Fprintf(&b, "func (w *%s) EcsLoad(dec %s.Decoder, remap *%s.IdRemap) (func(), error) {\n", name, alias, alias)
	fmt.Fprintf(&b, "\treturn w.EcsLoadNamed(dec, remap, w.EcsStorages())\n}\n\n")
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
	// Any other name is an implicit storage of the world, or a storage
	// this build does not have: an invalid save.
	b.WriteString("\t\tdefault:\n")
	fmt.Fprintf(&b, "\t\t\ts := %s.ImplicitStorageNamed(_%sId, st.Name)\n", alias, name)
	b.WriteString("\t\t\tif s == nil {\n\t\t\t\treturn nil, " + alias + ".ErrInvalidSave\n\t\t\t}\n")
	b.WriteString("\t\t\tcommit, err := s.EcsLoadPrepareNamed(dec, remap, st)\n")
	b.WriteString("\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n")
	b.WriteString("\t\t\tcommits = append(commits, commit)\n")
	b.WriteString("\t\t}\n\t}\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\tif !seen[%q] {\n\t\tcommits = append(commits, func() { w.%s.Reset() })\n\t}\n", f.typeName, f.field)
	}
	fmt.Fprintf(&b, "\tfor _, s := range %s.ImplicitStorages(_%sId) {\n", alias, name)
	b.WriteString("\t\tif !seen[s.TypeName()] {\n\t\t\tcommits = append(commits, s.Reset)\n\t\t}\n\t}\n")
	b.WriteString("\treturn func() {\n\t\tfor _, commit := range commits {\n\t\t\tcommit()\n\t\t}\n\t}, nil\n}\n\n")

	// Save and Load of one world are ecs.Save/ecs.Load with just this world:
	// every other world is temporary for that save.
	fmt.Fprintf(&b, "func (w *%s) Save(enc %s.Encoder) error {\n\treturn %s.Save(enc, w)\n}\n\n", name, alias, alias)
	fmt.Fprintf(&b, "func (w *%s) Load(dec %s.Decoder) error {\n\treturn %s.Load(dec, w)\n}\n\n", name, alias, alias)
	return b.String()
}

func packageFullName(ctx *gone.Context, spec *gone.Spec) string {
	pkg := ""
	if ctx != nil {
		pkg = ctx.PkgPath
	}
	if pkg == "" {
		pkg = packageName(spec)
	}
	return pkg
}

func typeFullName(ctx *gone.Context, spec *gone.Spec) string {
	pkg := ""
	if ctx != nil {
		pkg = ctx.PkgPath
	}
	if pkg == "" {
		pkg = packageName(spec)
	}
	return pkg + "." + spec.Name()
}

func componentDescFields(td *syntax.TypeDecl, file *syntax.File) []descField {
	st, ok := td.Type.(*syntax.StructType)
	if !ok {
		return nil
	}
	var fields []descField
	for idx, f := range st.FieldList {
		if f == nil {
			continue
		}
		// Every field takes part in the schema hash, including embedded
		// fields (empty name) and types typeRef does not model (slices,
		// maps, generic instances...): their structure is saved too.
		name := ""
		if f.Name != nil {
			name = f.Name.Value
		}
		typ := syntax.String(f.Type)
		if expr, _, pointer, ok := typeRef(f.Type, file); ok {
			typ = fieldTypeString(expr, pointer)
		}
		fields = append(fields, descField{name: name, typ: typ, flags: fieldFlagsAt(st, idx)})
	}
	return fields
}

func packageName(spec *gone.Spec) string {
	if spec != nil && spec.File != nil && spec.File.PkgName != nil {
		return spec.File.PkgName.Value
	}
	return "p"
}

func line(pos syntax.Pos, b *strings.Builder) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}

// entityRare reads the options of the entity's own embedded ecs.MetaTag:
// ecs:"rare" for an entity expected in one copy, ecs:"rare: n" for n
// copies (D41). It returns 0 for an ordinary entity.
func entityRare(spec *gone.Spec, sink gone.Sink) int {
	st := spec.Struct
	for i, f := range st.FieldList {
		if f == nil || f.Name != nil || !isRuntimeMarker(f.Type) || i >= len(st.TagList) || st.TagList[i] == nil {
			continue
		}
		raw, err := strconv.Unquote(st.TagList[i].Value)
		if err != nil {
			continue
		}
		for _, part := range strings.Split(reflect.StructTag(raw).Get("ecs"), ",") {
			name, val, hasVal := strings.Cut(part, ":")
			if strings.TrimSpace(name) != "rare" {
				continue
			}
			if !hasVal {
				return 1
			}
			n, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || n < 1 {
				sink.Errorf(f.Pos(), "ecs: entity %s: ecs:\"rare: %s\": want a positive number of copies (D41)", spec.Name(), strings.TrimSpace(val))
				return 0
			}
			return n
		}
	}
	return 0
}
