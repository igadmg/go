// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// pkgState is what the generator collects from one package (collectPackage)
// and what its phases add while they emit: the descriptors to register and
// the outputs.
type pkgState struct {
	ctx  *gone.Context
	sink gone.Sink

	pkg    string          // the package in full names (packagePath)
	user   map[string]bool // "Type.Method" the package declares
	comps  *components
	events map[string]bool // local event types (ecs:"event")
	ext    *importedTypes

	entities       []*entityMeta
	byName         map[string]*entityMeta
	componentNames map[string]bool // local components used by entities and queries
	worldSpecs     []*gone.Spec
	queries        []*queryMeta
	firstSpec      *gone.Spec // where package-level declarations go
	schema         *schemaState

	hashMemo          map[string]typeHash // componentHash
	componentByName   map[string]*componentDesc
	componentTypeVars []string
	descVars          []string
	dtos              map[string][]dtoField
	hand              map[string]*handDto // DTOs written by hand (D108)
	outputs           []gone.Output
}

// collectPackage reads the package: its components, events, entities
// (flattened with their bases), worlds and queries, and opens the schema
// manifest.
func collectPackage(ctx *gone.Context, sink gone.Sink) *pkgState {
	special := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil {
			special[spec.Name()] = true
		}
	}

	// Components are plain structs. GONE declarations are already lowered by
	// this point, so scan the syntax tree and exclude entity/query/world names.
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
				structDecl[td.Name.Value] = td
				structFile[td.Name.Value] = f
			}
		}
	}

	events := make(map[string]bool)
	for name, td := range structDecl {
		if isEventDecl(structFile[name], td) && gone.IsGoneSource(structFile[name]) {
			events[name] = true
		}
	}

	ext := newImportedTypes(ctx.Imports, sink)
	comps := newComponents(ctx.Files, structDecl, structFile, ext)
	// componentRef is typeRef with the identity of the component in key: the
	// type that an alias stands for (R71).
	componentRef := func(t syntax.Expr, file *syntax.File) (expr, key string, pointer, ok bool) {
		expr, key, pointer, ok = typeRef(t, file)
		if !ok {
			return
		}
		if op, isPtr := t.(*syntax.Operation); isPtr {
			t = op.X
		}
		if k := comps.key(t, file); k != "" {
			key = k
		}
		return
	}
	hierarchy := gone.EntityHierarchy(ctx.Specs)
	entityNames := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil && spec.Kind == syntax.GoneEntity {
			entityNames[spec.Name()] = true
		}
	}

	componentNames := make(map[string]bool)
	var entities []*entityMeta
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
				expr, key, pointer, ok := componentRef(f.Type, spec.File)
				if !ok {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s: unsupported type %s (use *Struct or *pkg.Struct)", em.name, f.Name.Value, syntax.String(f.Type))
					continue
				}
				// Imported selector types are assumed to be components; local
				// names need a struct declaration in this package.
				if !imported(key) && structDecl[key] == nil {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s is not a component (use *Struct)", em.name, f.Name.Value)
					continue
				}
				if !imported(key) {
					componentNames[key] = true
				}
				if fieldFlagsAt(spec.Struct, i)&flagRead != 0 {
					sink.Errorf(f.Pos(), "ecs: entity %s field %s: ecs:\"read\" applies to query fields (D114)", em.name, f.Name.Value)
				}
				_, spelled, _, _ := typeRef(f.Type, spec.File)
				pkg, _, _ := splitKey(spelled)
				field := entityField{
					name:  f.Name.Value,
					expr:  expr,
					key:   key,
					pkg:   pkg,
					flags: fieldFlagsAt(spec.Struct, i),
					noAs:  accessorsOffAt(spec.Struct, i),
					pos:   f.Pos(),
				}
				if !pointer {
					if field.fill = findFiller(ctx.Files, em, &field, comps, sink); field.fill == nil {
						continue
					}
					field.flags |= flagComputed
				}
				own.fields = append(own.fields, field)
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
		flattenEntity(em, own, base, comps, sink)
		checkOneComponent(em, base, sink)
		setDims(em, sink)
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
	pkg := packagePath(ctx)
	for _, em := range entities {
		flatten(em, map[*entityMeta]bool{})
		if !em.abstract {
			// A field of the base is spelled as in the base's file (R70).
			for i := range em.fields {
				if f := &em.fields[i]; f.pkg != "" && importKey(em.spec.File, strings.TrimSuffix(f.expr, "."+lastTypeName(f.expr)), "") != f.pkg+"." {
					f.expr = importQualifier(nil, em.spec.File, f.pkg) + "." + lastTypeName(f.expr)
				}
			}
			buildComponentStorage(em)
			for i := range em.components {
				c := &em.components[i]
				c.fullName = canonicalMetaKey(pkg, c.key)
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
		byType := make(map[string]string)
		for _, we := range spec.WorldEntities {
			key := we.Field
			if key == "" {
				key = we.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			typ, event := we.Name, events[we.Name]
			if we.Pkg != "" {
				typ = importKey(spec.File, we.Pkg, we.Name)
				event = ext.isEvent(typ)
			}
			if first, ok := byType[typ]; ok && !event {
				// An id names the storage by the world and the type.
				sink.Errorf(we.Pos, "ecs: world %s lists entity %s twice, as %s and as %s; a world has one storage of a type", spec.Name(), we.Type, first, key)
				continue
			}
			byType[typ] = key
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
		fields := queryFields(spec, structDecl, componentRef, sink)
		if len(fields) == 0 {
			continue
		}
		for _, f := range fields {
			if !imported(f.key) {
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
	} else if spec := dtoSpec(ctx.Files); spec != nil {
		firstSpec = spec
		if _, err := ensureImport(spec.File, runtimePath, runtimeName); err != nil {
			sink.Errorf(spec.Pos(), "ecs: components: %v", err)
		}
	}
	// A component with a DTO may be saved by the entities of any package:
	// Load looks its descriptor up by name (R77).
	var dtos map[string][]dtoField
	var hand map[string]*handDto
	if firstSpec != nil {
		hand = findHandDtos(ctx.Files)
		for _, name := range slices.Sorted(maps.Keys(hand)) {
			hand[name].check(sink)
			componentNames[name] = true
		}
		dtos = localDtos(comps, hand, sink)
		for name := range dtos {
			componentNames[name] = true
		}
	}
	comps.checkGoTags(componentNames, sink)
	comps.checkRenamedMethods(ctx.Files, entities, componentNames, sink)
	var schema *schemaState
	if firstSpec != nil {
		schema = newSchemaState(stateDir(ctx, firstSpec.File), firstSpec.File)
		if schema.err != nil {
			sink.Errorf(firstSpec.Pos(), "ecs: cannot read the history of schema versions: %v; repair the file (a merge conflict?), its versions tell old saves from new ones", schema.err)
		}
	}

	return &pkgState{
		ctx:             ctx,
		sink:            sink,
		pkg:             pkg,
		user:            gone.MethodKeys(ctx.Files),
		comps:           comps,
		events:          events,
		ext:             ext,
		entities:        entities,
		byName:          byName,
		componentNames:  componentNames,
		dtos:            dtos,
		hand:            hand,
		worldSpecs:      worldSpecs,
		queries:         queries,
		firstSpec:       firstSpec,
		schema:          schema,
		hashMemo:        make(map[string]typeHash),
		componentByName: make(map[string]*componentDesc),
	}
}

func queryFields(spec *gone.Spec, structs map[string]*syntax.TypeDecl, componentRef func(syntax.Expr, *syntax.File) (string, string, bool, bool), sink gone.Sink) []queryField {
	if spec == nil || spec.Struct == nil {
		return nil
	}
	var fields []queryField
	for i, f := range spec.Struct.FieldList {
		if f == nil {
			continue
		}
		if f.Name == nil {
			if gone.RuntimeMarker(spec.File, f.Type) == "" {
				sink.Errorf(f.Pos(), "ecs: query %s embeds %s: a query is not made of other queries or components (D103); list the components as named fields", spec.Name(), syntax.String(f.Type))
			}
			continue
		}
		expr, key, pointer, ok := componentRef(f.Type, spec.File)
		if !ok {
			sink.Errorf(f.Pos(), "ecs: query %s field %s: unsupported type %s (use *Struct or *pkg.Struct)", spec.Name(), f.Name.Value, syntax.String(f.Type))
			continue
		}
		if structs[key] == nil && !imported(key) {
			sink.Errorf(f.Pos(), "ecs: query %s field %s is not a component", spec.Name(), f.Name.Value)
			continue
		}
		flags := fieldFlagsAt(spec.Struct, i)
		if flags&(flagVirtual|flagAbstract) != 0 {
			sink.Errorf(f.Pos(), "ecs: query %s field %s: virtual and abstract apply to entity fields, not to queries (D35)", spec.Name(), f.Name.Value)
			continue
		}
		if flags&flagAbsent != 0 && flags&flagOptional != 0 {
			sink.Errorf(f.Pos(), "ecs: query %s field %s is both ecs:\"absent\" and ecs:\"optional\"", spec.Name(), f.Name.Value)
			continue
		}
		if flags&flagAbsent != 0 && flags&flagRead != 0 {
			sink.Errorf(f.Pos(), "ecs: query %s field %s is both ecs:\"absent\" and ecs:\"read\": there is nothing to read", spec.Name(), f.Name.Value)
			continue
		}
		if f.Name.Value == "_" && flags&flagAbsent == 0 {
			sink.Errorf(f.Pos(), "ecs: query %s: only an ecs:\"absent\" field may be blank", spec.Name())
			continue
		}
		if !pointer {
			// A value field holds a copy of the component: it is only read
			// (D130).
			switch {
			case flags&flagAbsent != 0:
				sink.Errorf(f.Pos(), "ecs: query %s field %s must be a pointer: *%s: there is nothing to copy from an ecs:\"absent\" component", spec.Name(), f.Name.Value, expr)
				continue
			case flags&flagOptional != 0:
				sink.Errorf(f.Pos(), "ecs: query %s field %s must be a pointer: *%s with ecs:\"read\" if it is only read: a value cannot tell that an ecs:\"optional\" component is missing (D130)", spec.Name(), f.Name.Value, expr)
				continue
			case flags&flagRead != 0:
				sink.Errorf(f.Pos(), "ecs: query %s field %s: a value is only read as it is: remove ecs:\"read\", or use *%s to read without a copy (D130)", spec.Name(), f.Name.Value, expr)
				continue
			}
			flags |= flagRead
		}
		fields = append(fields, queryField{name: f.Name.Value, expr: expr, key: key, value: !pointer, flags: flags, noAs: accessorsOffAt(spec.Struct, i), optionalGroup: optionalGroupAt(spec.Struct, i)})
	}
	return fields
}

// buildComponentStorage gives every field of em its column. A computed one
// has none.
func buildComponentStorage(em *entityMeta) {
	used := make(map[string]bool)
	for i := range em.fields {
		f := &em.fields[i]
		if f.fill != nil {
			continue
		}
		base := "comp" + upperCamel(lastTypeName(f.expr))
		field := base
		for n := 2; used[field]; n++ {
			field = base + fmt.Sprint(n)
		}
		used[field] = true
		f.storage = field
		em.components = append(em.components, componentMeta{
			field: field,
			expr:  f.expr,
			key:   f.key,
			save:  f.save,
		})
	}
}

// entityRare reads the options of the entity's own embedded ecs.MetaTag:
// ecs:"rare" for an entity expected in one copy, ecs:"rare: n" for n
// copies (D41). It returns 0 for an ordinary entity.
func entityRare(spec *gone.Spec, sink gone.Sink) int {
	st := spec.Struct
	for i, f := range st.FieldList {
		if f == nil || f.Name != nil || gone.RuntimeMarker(spec.File, f.Type) == "" || i >= len(st.TagList) || st.TagList[i] == nil {
			continue
		}
		raw, err := strconv.Unquote(st.TagList[i].Value)
		if err != nil {
			continue
		}
		for _, o := range gone.ParseECSTag(raw).Options {
			if o.Name != "rare" {
				continue
			}
			if !o.HasValue {
				return 1
			}
			n, err := strconv.Atoi(o.Value)
			if err != nil || n < 1 {
				sink.Errorf(f.Pos(), "ecs: entity %s: ecs:\"rare: %s\": want a positive number of copies (D41)", spec.Name(), o.Value)
				return 0
			}
			return n
		}
	}
	return 0
}
