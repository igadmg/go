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
//	func (s *MoverStorage) Make() Mover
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
//	for e := range w.Mover.Enum() { ... }
//
// Queries take storages: EachMoverQuery(&w.Mover) returns ecs.Seq[MoverQuery].
type Generator struct{}

// New returns the ECS generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "ecs" }

func (*Generator) Modes() gone.Mode { return gone.ModeSyntax }

func (*Generator) Applicable([]*syntax.File) bool { return false }

func (*Generator) NeedsTypes() bool { return false }

type entityField struct {
	name      string
	expr      string // source type expression, e.g. Name or input.Component
	key       string // canonical component identity
	pointer   bool
	component bool
	storage   string // generated ComponentStorage field
	flags     uint32
}

type componentMeta struct {
	field    string
	expr     string
	typeName string
}

type entityMeta struct {
	name       string
	spec       *gone.Spec
	fields     []entityField
	components []componentMeta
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

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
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

	componentNames := make(map[string]bool)
	var entities []*entityMeta
	descVars := make([]string, 0)
	byName := make(map[string]*entityMeta)
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneEntity {
			continue
		}
		em := &entityMeta{name: spec.Name(), spec: spec}
		if spec.Struct != nil {
			for i, f := range spec.Struct.FieldList {
				if f == nil || f.Name == nil || f.Name.Value == "_store" {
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
					sink.Errorf(spec.Pos(), "ecs: entity %s field %s is not a component (use *Struct)", em.name, f.Name.Value)
					continue
				}
				if !pointer {
					sink.Errorf(spec.Pos(), "ecs: entity %s field %s must be a pointer component", em.name, f.Name.Value)
					continue
				}
				if !strings.Contains(key, ".") {
					componentNames[key] = true
				}
				em.fields = append(em.fields, entityField{
					name:      f.Name.Value,
					expr:      expr,
					key:       key,
					pointer:   pointer,
					component: component,
					flags:     fieldFlagsAt(spec.Struct, i),
				})
			}
		}
		buildComponentStorage(em)
		entities = append(entities, em)
		byName[em.name] = em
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
			if byName[we.Name] == nil {
				sink.Errorf(spec.Pos(), "ecs: world %s lists unknown entity %s", spec.Name(), we.Type)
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
		schema = newSchemaState(firstSpec.File)
	}

	var outputs []gone.Output
	componentByName := make(map[string]*componentDesc)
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
				version, hash := schema.add(full, kindComponent, fields, nil)
				cd := &componentDesc{name: name, fullName: full, fields: fields, version: version, hash: hash}
				componentByName[name] = cd
				b.WriteString(renderDesc(alias, "_"+name+"Desc", full, "KindComponent", version, fields))
				descVars = append(descVars, "_"+name+"Desc")
			}
			decls, err := gone.ParseGenerated(b.String())
			if err != nil {
				return nil, fmt.Errorf("ecs: generated component descriptors: %w", err)
			}
			outputs = append(outputs, gone.Output{File: outSpec.File, Decls: decls})
		}
	}

	for _, em := range entities {
		if em.spec.File == nil {
			sink.Errorf(em.spec.Pos(), "ecs: entity %q has no source file", em.name)
			continue
		}
		alias, ok := gone.ImportAlias(em.spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(em.spec.Pos(), "ecs: entity %s: add import %q", em.name, runtimePath)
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
		decls, err := gone.ParseGenerated(renderStorage(em, alias, full, version))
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
		src, ok := renderQuery(spec, fields, entities, alias, full, version, sink)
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
			fmt.Fprintf(&b, "\t\t&_%sType,\n", em.name)
		}
		fmt.Fprintf(&b, "\t}, []*%s.TypeDesc{\n", alias)
		for _, d := range descVars {
			fmt.Fprintf(&b, "\t\t%s,\n", d)
		}
		b.WriteString("\t})\n")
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
			fields = append(fields, worldSaveField{field: field})
		}
		decls, err := gone.ParseGenerated(renderWorldSave(spec, fields, alias))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated world save for %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}

	if schema != nil {
		schema.write()
	}
	writePackageMeta(ctx, firstSpec, entities, queries, worldSpecs)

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
	if st == nil || i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
		return 0
	}
	return parseFieldFlags(st.TagList[i].Value)
}

func parseFieldFlags(lit string) uint32 {
	value, err := strconv.Unquote(lit)
	if err != nil {
		return 0
	}
	tag := reflect.StructTag(value).Get("ecs")
	if tag == "" {
		return 0
	}
	var flags uint32
	for _, part := range strings.Split(tag, ",") {
		name := strings.TrimSpace(part)
		if i := strings.IndexByte(name, ':'); i >= 0 {
			name = strings.TrimSpace(name[:i])
		}
		switch name {
		case "a":
			flags |= flagA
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
	return flags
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

func renderDesc(alias, varName, fullName, kind string, version int, fields []descField) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = &%s.TypeDesc{\n", varName, alias)
	fmt.Fprintf(&b, "\tName: %q,\n", fullName)
	fmt.Fprintf(&b, "\tKind: %s.%s,\n", alias, kind)
	fmt.Fprintf(&b, "\tVersion: %d,\n\tFields: []%s.FieldDesc{\n", version, alias)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t{Name: %q, Type: %q, Flags: %d},\n", f.name, f.typ, f.flags)
	}
	b.WriteString("\t},\n}\n\n")
	return b.String()
}

func renderStorage(em *entityMeta, alias, fullName string, version int) string {
	name := em.name
	storage := gone.StorageTypeName(name)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	line(em.spec.Pos(), &b)

	fmt.Fprintf(&b, "var _%sType = %s.TypeId{Name: %q, Version: %d}\n\n", name, alias, fullName, version)

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindArchetype", version, entityDescFields(em)))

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

	fmt.Fprintf(&b, "func New%s() *%s {\n\treturn &%s{}\n}\n\n", storage, storage, storage)

	fmt.Fprintf(&b, "func (s *%s) initBase() {\n", storage)
	fmt.Fprintf(&b, "\tif _%sType.Id == 0 {\n", name)
	b.WriteString("\t\tRegisterWorld()\n\t}\n")
	fmt.Fprintf(&b, "\tif s.BaseStorage == nil {\n")
	fmt.Fprintf(&b, "\t\tb := %s.MakeBaseStorageWorld(_%sType.Id, s.world)\n", alias, name)
	b.WriteString("\t\ts.BaseStorage = &b\n\t}\n")
	fmt.Fprintf(&b, "\t%s.RegisterStorage(s.world, s)\n", alias)
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (s *%s) TypeName() string {\n\treturn _%sType.Name\n}\n\n", storage, name)
	fmt.Fprintf(&b, "func (s *%s) SetWorld(world %s.WorldT) {\n", storage, alias)
	b.WriteString("\ts.world = world\n")
	b.WriteString("\tif s.BaseStorage != nil {\n\t\ts.BaseStorage.SetWorld(world)\n\t}\n}\n\n")
	fmt.Fprintf(&b, "func (s *%s) Version() int {\n\treturn _%sDesc.Version\n}\n\n", storage, name)
	fmt.Fprintf(&b, "func (s *%s) ClearAll() {\n\ts.Reset()\n}\n\n", storage)

	fmt.Fprintf(&b, "func (s *%s) Make() %s {\n", storage, name)
	b.WriteString("\ts.initBase()\n")
	b.WriteString("\te := " + name + "{}\n")
	b.WriteString("\te.Id = s.ForgeId()\n")
	b.WriteString("\te._store = s\n")
	if len(em.components) > 0 {
		b.WriteString("\tindex := e.Id.GetIndex()\n")
		for _, c := range em.components {
			fmt.Fprintf(&b, "\ts.%s.Reserve(index + 1)\n", c.field)
			fmt.Fprintf(&b, "\t*s.%s.Item(index) = *new(%s)\n", c.field, c.expr)
		}
		for _, f := range em.fields {
			if f.component && f.pointer {
				fmt.Fprintf(&b, "\te.%s = s.%s.Item(index)\n", f.name, f.storage)
			}
		}
	}
	b.WriteString("\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) entityAt(id %s.Id) %s {\n", storage, alias, name)
	b.WriteString("\te := " + name + "{}\n\te.Id = id\n")
	b.WriteString("\te._store = s\n")
	if len(em.components) > 0 {
		b.WriteString("\tindex := id.GetIndex()\n")
		for _, f := range em.fields {
			if f.component && f.pointer {
				fmt.Fprintf(&b, "\te.%s = s.%s.Item(index)\n", f.name, f.storage)
			}
		}
	}
	b.WriteString("\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Enum() func(yield func(%s) bool) {\n", storage, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)
	b.WriteString("\t\tfor id := range s.EntityIds() {\n")
	b.WriteString("\t\t\tif !yield(s.entityAt(id)) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Len() int {\n", storage)
	b.WriteString("\tif s.BaseStorage == nil {\n\t\treturn 0\n\t}\n")
	b.WriteString("\treturn int(s.EntitiesCount())\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Each(fn func(%s)) {\n", storage, name)
	b.WriteString("\tfor e := range s.Enum() {\n\t\tfn(e)\n\t}\n}\n\n")

	fmt.Fprintf(&b, "type %sRef struct {\n\tId %s.Id\n\tstore *%s\n}\n\n", name, alias, storage)

	fmt.Fprintf(&b, "func (e %s) Ref() %sRef {\n", name, name)
	b.WriteString("\treturn " + name + "Ref{Id: e.Id, store: e._store}\n}\n\n")

	// The Id (world + type) is the source of truth; store is only a cache.
	// It is nil for a ref decoded from a save or built as XRef{Id: id}, so
	// both Get and Release resolve the storage through the registry.
	fmt.Fprintf(&b, "func (r %sRef) ecsStore() *%s {\n", name, storage)
	b.WriteString("\tif r.store != nil {\n\t\treturn r.store\n\t}\n")
	fmt.Fprintf(&b, "\ts, _ := %s.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*%s)\n", alias, storage)
	b.WriteString("\treturn s\n}\n\n")

	fmt.Fprintf(&b, "func (r %sRef) Get() (%s, bool) {\n", name, name)
	b.WriteString("\ts := r.ecsStore()\n")
	b.WriteString("\tif s == nil {\n\t\treturn " + name + "{}, false\n\t}\n")
	b.WriteString("\treturn s.load(r.Id)\n}\n\n")

	fmt.Fprintf(&b, "func (r %sRef) Release() bool {\n", name)
	b.WriteString("\ts := r.ecsStore()\n")
	b.WriteString("\tif s == nil {\n\t\treturn false\n\t}\n")
	b.WriteString("\treturn s.release(r.Id)\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) load(id %s.Id) (%s, bool) {\n", storage, alias, name)
	b.WriteString("\tif s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {\n")
	b.WriteString("\t\treturn " + name + "{}, false\n\t}\n")
	b.WriteString("\treturn s.entityAt(id), true\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) release(id %s.Id) bool {\n", storage, alias)
	b.WriteString("\tif s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {\n")
	b.WriteString("\t\treturn false\n\t}\n")
	b.WriteString("\tindex := id.GetIndex()\n")
	b.WriteString("\ts.BaseStorage.Free(id)\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t*s.%s.Item(index) = *new(%s)\n", c.field, c.expr)
	}
	b.WriteString("\treturn true\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Free(e %s) bool {\n", storage, name)
	b.WriteString("\treturn s.release(e.Id)\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Save(w %s.Encoder) error {\n", storage, alias)
	b.WriteString("\ts.initBase()\n")
	b.WriteString("\tids := make([]" + alias + ".Id, 0, s.Len())\n")
	b.WriteString("\tfor id := range s.EntityIds() {\n\t\tids = append(ids, id)\n\t}\n")
	b.WriteString("\tif err := w.Encode(ids); err != nil {\n\t\treturn err\n\t}\n")
	for i, c := range em.components {
		fmt.Fprintf(&b, "\tvals%d := make([]%s, len(ids))\n", i, c.expr)
		fmt.Fprintf(&b, "\tfor j, id := range ids {\n\t\tvals%d[j] = *s.%s.Item(id.GetIndex())\n\t}\n", i, c.field)
		fmt.Fprintf(&b, "\tif err := w.Encode(vals%d); err != nil {\n\t\treturn err\n\t}\n", i)
	}
	b.WriteString("\treturn nil\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Load(w %s.Decoder) error {\n", storage, alias)
	b.WriteString("\treturn s.LoadRemap(w, nil)\n}\n\n")

	// LoadRemap reads what Save wrote. Ids of the storage itself are rebound
	// to it by RestoreID; ids inside components (refs to other entities) are
	// translated with remap, built from the save header's name->id tables.
	fmt.Fprintf(&b, "func (s *%s) LoadRemap(w %s.Decoder, remap *%s.IdRemap) error {\n", storage, alias, alias)
	b.WriteString("\ts.Reset()\n")
	b.WriteString("\tvar ids []" + alias + ".Id\n")
	b.WriteString("\tif err := w.Decode(&ids); err != nil {\n\t\treturn err\n\t}\n")
	for i, c := range em.components {
		fmt.Fprintf(&b, "\tvar vals%d []%s\n", i, c.expr)
		fmt.Fprintf(&b, "\tif err := w.Decode(&vals%d); err != nil {\n\t\treturn err\n\t}\n", i)
		fmt.Fprintf(&b, "\tif len(vals%d) != len(ids) {\n\t\treturn %s.ErrInvalidSave\n\t}\n", i, alias)
		fmt.Fprintf(&b, "\tremap.Apply(&vals%d)\n", i)
	}
	if len(em.components) > 0 {
		b.WriteString("\tfor i, id := range ids {\n")
	} else {
		b.WriteString("\tfor _, id := range ids {\n")
	}
	b.WriteString("\t\tid, err := s.BaseStorage.RestoreID(id)\n")
	b.WriteString("\t\tif err != nil {\n\t\t\treturn err\n\t\t}\n")
	if len(em.components) > 0 {
		b.WriteString("\t\tindex := id.GetIndex()\n")
	} else {
		b.WriteString("\t\t_ = id\n")
	}
	for i, c := range em.components {
		fmt.Fprintf(&b, "\t\ts.%s.Reserve(index + 1)\n", c.field)
		fmt.Fprintf(&b, "\t\t*s.%s.Item(index) = vals%d[i]\n", c.field, i)
	}
	b.WriteString("\t}\n\ts.BaseStorage.FinishRestore()\n\treturn nil\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Reset() {\n", storage)
	b.WriteString("\ts.initBase()\n\ts.FreeAll()\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.Clear()\n", c.field)
	}
	b.WriteString("}\n\n")

	return b.String()
}

type queryMatch struct {
	entity *entityMeta
	fields []string
}

func matchQuery(fields []queryField, entities []*entityMeta) []queryMatch {
	var matches []queryMatch
	for _, em := range entities {
		names := make([]string, len(fields))
		ok := true
		for i, qf := range fields {
			found := ""
			for _, ef := range em.fields {
				if !ef.component || ef.key != qf.key || ef.pointer != qf.pointer {
					continue
				}
				found = ef.name
				break
			}
			if found == "" {
				ok = false
				break
			}
			names[i] = found
		}
		if ok {
			matches = append(matches, queryMatch{entity: em, fields: names})
		}
	}
	return matches
}

func renderQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, alias, fullName string, version int, sink gone.Sink) (string, bool) {
	name := spec.Name()
	matches := matchQuery(fields, entities)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindQuery", version, queryDescFields(fields)))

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
			fmt.Fprintf(&b, "\t\t\t\t\t\t%s: e.%s,\n", qf.name, m.fields[j])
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
		})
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
	field string
}

func renderWorldSave(spec *gone.Spec, fields []worldSaveField, alias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)
	fmt.Fprintf(&b, "var _%sId %s.WorldT\n\n", spec.Name(), alias)

	fmt.Fprintf(&b, "func New%s() *%s {\n", spec.Name(), spec.Name())
	fmt.Fprintf(&b, "\tw := &%s{}\n", spec.Name())
	for _, f := range fields {
		fmt.Fprintf(&b, "\tw.%s.SetWorld(_%sId)\n", f.field, spec.Name())
	}
	b.WriteString("\treturn w\n}\n\n")

	fmt.Fprintf(&b, "func (w *%s) Save(enc %s.Encoder) error {\n", spec.Name(), alias)
	fmt.Fprintf(&b, "\theader := %s.SaveHeader{\n", alias)
	fmt.Fprintf(&b, "\t\tFormat: %s.SaveFormat,\n", alias)
	fmt.Fprintf(&b, "\t\tSchema: %s.CurrentSchema().Header(),\n", alias)
	fmt.Fprintf(&b, "\t\tTypes:  %s.SavedTypeIds(),\n", alias)
	fmt.Fprintf(&b, "\t\tWorlds: %s.SavedWorldIds(),\n", alias)
	b.WriteString("\t\tStorages: []" + alias + ".SaveStorage{\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t\t{Name: w.%s.TypeName(), Version: w.%s.Version(), Hash: w.%s.EcsDesc().Fingerprint()},\n", f.field, f.field, f.field)
	}
	b.WriteString("\t\t},\n\t}\n")
	b.WriteString("\tif err := enc.Encode(header); err != nil {\n\t\treturn err\n\t}\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "\tif err := w.%s.Save(enc); err != nil {\n\t\treturn err\n\t}\n", f.field)
	}
	b.WriteString("\treturn nil\n}\n\n")

	fmt.Fprintf(&b, "func (w *%s) Load(dec %s.Decoder) error {\n", spec.Name(), alias)
	fmt.Fprintf(&b, "\tvar header %s.SaveHeader\n", alias)
	b.WriteString("\tif err := dec.Decode(&header); err != nil {\n\t\treturn err\n\t}\n")
	fmt.Fprintf(&b, "\tif header.Format != %s.SaveFormat {\n\t\treturn %s.ErrInvalidSave\n\t}\n", alias, alias)
	fmt.Fprintf(&b, "\tif err := %s.CurrentSchema().Check(header.SavedSchema()); err != nil {\n\t\treturn err\n\t}\n", alias)
	fmt.Fprintf(&b, "\tif len(header.Storages) != %d {\n\t\treturn %s.ErrInvalidSave\n\t}\n", len(fields), alias)
	for i, f := range fields {
		fmt.Fprintf(&b, "\tif header.Storages[%d].Name != w.%s.TypeName() {\n\t\treturn %s.ErrInvalidSave\n\t}\n", i, f.field, alias)
	}
	if len(fields) > 0 {
		b.WriteString("\tremap := header.IdRemap()\n")
	}
	for _, f := range fields {
		fmt.Fprintf(&b, "\tif err := w.%s.LoadRemap(dec, remap); err != nil {\n\t\treturn err\n\t}\n", f.field)
	}
	b.WriteString("\treturn nil\n}\n\n")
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
