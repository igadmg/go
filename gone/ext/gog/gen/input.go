// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gone.ext/internal/codegen"
)

// The input scheme generator follows gogen-gog: an item type (KeyInputEntity,
// BoundKeyInputEntity, ...) declares, in a gog:"input" tag on one of its
// fields, how a DSL field maps to Go. The generator resolves the type by the
// name used in the tag, renders the templates with the DSL values as Go
// expressions, and emits the code that makes the entity and points its
// callbacks at the handler method. There is no engine-neutral descriptor in
// the middle: the generated file is ordinary Go and the compiler checks it.
//
// The tag on an item type looks like this (an entity field, not ecs.MetaTag:
// GONE lowering rewrites the MetaTag and keeps only its ecs options):
//
//	gog:"input: {
//	    Bound: {'.SetBound': '${bound}'},
//	    Input: {
//	        Key: ['input.KeySet${key}', '${keyfn}'],
//	        'func(mask input.KeyMask)': {OnPress: 'func(mask input.KeyMask) { i_func(mask) }'},
//	    }
//	}"
//
// A value list is a list of alternatives: the first template whose ${...}
// placeholders all have a DSL value wins. An array DSL value renders as a Go
// composite literal ({a, b}), not as fmt.Sprint's [a b].

// inputSpec is the parsed gog:"input: ..." of one method.
type inputSpec struct {
	Schemes   map[string]*inputScheme
	Condition string
	Group     string // .group, or "" for a trigger that is always built
}

// autoGroup is the group of a method without .group: its triggers are built
// with the scheme. Those of any other group are built only on an entity whose
// input component has loaded it (InputSchemeComponent.LoadGroups).
const autoGroup = "auto"

type inputScheme struct {
	Name  string
	Items []inputItem
}

type inputItem struct {
	Name      string
	Kind      string
	Props     *tagNode // a map
	Fn        string
	Sig       string
	Condition string
	Group     string
	pos       token.Pos // of the method: its file gives the names in the tag

	// source is the package of the method, for an item of the spec that
	// resolveInputSpec made.
	source *inputSource
}

// collectInputs finds input doc tags on entity methods. Items with the same
// trigger name are kept: .enabled branches of one trigger are several
// assignments to the same field, as in gogen-gog.
func collectInputs(pkg *toolsPackage, entities []*entity) (map[*entity]*inputSpec, error) {
	if pkg == nil || pkg.TypesInfo == nil {
		return nil, nil
	}
	decls := map[types.Object]*ast.FuncDecl{}
	for _, file := range pkg.Syntax {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if obj := pkg.TypesInfo.Defs[fd.Name]; obj != nil {
				decls[obj] = fd
			}
		}
	}

	out := map[*entity]*inputSpec{}
	for _, e := range entities {
		for i := 0; i < e.typ.NumMethods(); i++ {
			fn := e.typ.Method(i)
			fd := decls[fn]
			if fd == nil {
				continue
			}
			spec, err := methodInput(fd)
			if err != nil {
				return nil, codegen.Errorf(fd.Name.Pos(), "%s.%s: %v", e.name, fn.Name(), err)
			}
			if spec == nil {
				continue
			}
			sig := signatureKey(fn)
			if out[e] == nil {
				out[e] = &inputSpec{Schemes: map[string]*inputScheme{}}
			}
			for name, scheme := range spec.Schemes {
				if out[e].Schemes[name] == nil {
					out[e].Schemes[name] = &inputScheme{Name: name}
				}
				for j := range scheme.Items {
					item := scheme.Items[j]
					item.Fn = fn.Name()
					item.Sig = sig
					item.pos = fd.Name.Pos()
					item.Condition = spec.Condition
					item.Group = spec.Group
					out[e].Schemes[name].Items = append(out[e].Schemes[name].Items, item)
				}
			}
		}
	}
	return out, nil
}

// methodInput returns the gog:"input: ..." of a method's doc comment, or nil.
//
// A comment may also speak of the tag: only one that starts a line must be
// right. Its key may be switched off by a leading _ or no_.
func methodInput(fd *ast.FuncDecl) (*inputSpec, error) {
	if fd.Doc == nil {
		return nil, nil
	}
	var b strings.Builder
	for _, c := range fd.Doc.List {
		text := c.Text
		text = strings.TrimPrefix(text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		b.WriteString(text)
		b.WriteByte('\n')
	}
	doc := b.String()
	starts := true
	at := tagLine.FindStringIndex(doc)
	if at == nil {
		starts = false
		i := strings.Index(doc, `gog:"`)
		if i < 0 {
			return nil, nil
		}
		at = []int{i, i + len(`gog:"`)}
	}
	value, n := codegen.QuotedValue(doc[at[1]-1:])
	if n < 0 {
		if !starts {
			return nil, nil
		}
		return nil, fmt.Errorf("the gog tag has no closing quote")
	}
	key, raw, ok := strings.Cut(value, ":")
	switch key = strings.TrimSpace(key); {
	case !ok || strings.HasPrefix(key, "_") || strings.HasPrefix(key, "no_"):
		return nil, nil
	case key != "input":
		if !starts {
			return nil, nil
		}
		return nil, fmt.Errorf("unknown key %q in the gog tag (a method has input)", key)
	}
	spec, err := parseInput(raw)
	if err != nil && !starts {
		return nil, nil
	}
	return spec, err
}

// tagLine finds a gog tag that starts a line, up to its opening quote.
var tagLine = regexp.MustCompile(`(?m)^[ \t]*gog:"`)

func parseInput(raw string) (*inputSpec, error) {
	root, err := parseFlow(raw)
	if err != nil {
		return nil, fmt.Errorf("gog input: %v", err)
	}
	if root.kind != tagMap {
		return nil, fmt.Errorf("gog input: expected a map of triggers")
	}
	spec := &inputSpec{Schemes: map[string]*inputScheme{}}
	if cond, ok := root.get(".enabled"); ok {
		if cond.kind != tagScalar || cond.str == "" {
			return nil, fmt.Errorf("gog input: .enabled: expected a condition")
		}
		if cond.str != "true" {
			spec.Condition = cond.str
		}
	}
	if group, ok := root.get(".group"); ok {
		if group.kind != tagScalar || group.str == "" {
			return nil, fmt.Errorf("gog input: .group: expected the name of a group")
		}
		if group.str != autoGroup {
			if !token.IsIdentifier(exportName(group.str)) {
				return nil, fmt.Errorf("gog input: .group: %q is not an identifier", group.str)
			}
			spec.Group = group.str
		}
	}
	for _, itemName := range root.sorted() {
		if itemName == ".enabled" || itemName == ".group" {
			continue
		}
		schemes := root.at(itemName)
		if schemes.kind != tagMap {
			return nil, fmt.Errorf("gog input: %s: expected a map of schemes", itemName)
		}
		for _, schemeName := range schemes.sorted() {
			def, err := resolveAlias(schemes, schemeName)
			if err != nil {
				return nil, fmt.Errorf("gog input: %s.%s: %v", itemName, schemeName, err)
			}
			// A scheme with no items (`desktop: {}`) still exists: it gets a
			// type with no trigger fields and an empty Build. It must not fall
			// back to default just because no item binds it.
			if spec.Schemes[schemeName] == nil {
				spec.Schemes[schemeName] = &inputScheme{Name: schemeName}
			}
			kind := ""
			for _, k := range def.sorted() {
				if strings.HasPrefix(k, "_") {
					continue // switched off
				}
				if kind != "" {
					return nil, fmt.Errorf("gog input: %s.%s has two item types, %s and %s", itemName, schemeName, kind, k)
				}
				kind = k
			}
			if kind == "" {
				continue
			}
			props := def.at(kind)
			if props.kind != tagMap {
				return nil, fmt.Errorf("gog input: %s.%s.%s: expected a map", itemName, schemeName, kind)
			}
			spec.Schemes[schemeName].Items = append(spec.Schemes[schemeName].Items, inputItem{
				Name:  itemName,
				Kind:  kind,
				Props: props,
			})
		}
	}
	if spec.Schemes["default"] == nil {
		spec.Schemes["default"] = &inputScheme{Name: "default"}
	}
	return spec, nil
}

// resolveAlias returns the definition of scheme name of a trigger: its map, or
// that of the scheme it names (`laptop: desktop`).
func resolveAlias(schemes *tagNode, name string) (*tagNode, error) {
	for range schemes.keys {
		def, ok := schemes.get(name)
		switch {
		case !ok:
			return nil, fmt.Errorf("the trigger has no scheme %s", name)
		case def.kind == tagMap:
			return def, nil
		case def.kind != tagScalar:
			return nil, fmt.Errorf("expected a map or the name of a scheme")
		}
		name = def.str
	}
	return nil, fmt.Errorf("the schemes name each other")
}

// inputTemplate is the gog:"input" tag of an item type.
type inputTemplate struct {
	Groups []*inputGroup
	pos    token.Pos // of the field with the tag
}

// inputGroup is one field of the item type (Input, Bound, DragSource, ...).
type inputGroup struct {
	Field  string
	Layout string // the method of a layout-only group ('.SetBound' -> SetBound)
	Fields []*inputField
	Funcs  []*inputFunc
}

type inputField struct {
	Name      string
	Templates []string
}

type inputFunc struct {
	Sig    string // signature without parameter names
	Fields []*inputField
}

// parseInputTemplate parses the tag value (without the gog:"input:" prefix).
func parseInputTemplate(raw string) (*inputTemplate, error) {
	root, err := parseFlow(raw)
	if err != nil {
		return nil, fmt.Errorf("input template: %v", err)
	}
	if root.kind != tagMap {
		return nil, fmt.Errorf("input template: expected a map")
	}
	t := &inputTemplate{}
	for _, groupName := range root.sorted() {
		gm := root.at(groupName)
		if gm.kind != tagMap {
			return nil, fmt.Errorf("input template %s: expected a map", groupName)
		}
		g := &inputGroup{Field: groupName}
		for _, name := range gm.sorted() {
			value := gm.at(name)
			switch {
			case strings.HasPrefix(name, "func("):
				if value.kind != tagMap {
					return nil, fmt.Errorf("input template %s.%s: expected a map", groupName, name)
				}
				f := &inputFunc{Sig: normalizeSignature(name)}
				if f.Fields, err = templateFields(value); err != nil {
					return nil, fmt.Errorf("input template %s.%s.%v", groupName, name, err)
				}
				g.Funcs = append(g.Funcs, f)
			case strings.HasPrefix(name, "."):
				g.Layout = name[1:]
			default:
				templates, err := templateStrings(value)
				if err != nil {
					return nil, fmt.Errorf("input template %s.%s: %v", groupName, name, err)
				}
				g.Fields = append(g.Fields, &inputField{Name: name, Templates: templates})
			}
		}
		sort.Slice(g.Funcs, func(i, j int) bool { return g.Funcs[i].Sig < g.Funcs[j].Sig })
		t.Groups = append(t.Groups, g)
	}
	return t, nil
}

// templateFields returns the templates of the fields of a map, by name.
func templateFields(m *tagNode) ([]*inputField, error) {
	var out []*inputField
	for _, name := range m.sorted() {
		templates, err := templateStrings(m.at(name))
		if err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
		out = append(out, &inputField{Name: name, Templates: templates})
	}
	return out, nil
}

func templateStrings(v *tagNode) ([]string, error) {
	switch v.kind {
	case tagScalar:
		return []string{v.str}, nil
	case tagList:
		out := make([]string, 0, len(v.list))
		for _, e := range v.list {
			if e.kind != tagScalar {
				return nil, fmt.Errorf("expected a list of strings")
			}
			out = append(out, e.str)
		}
		return out, nil
	}
	return nil, fmt.Errorf("expected a string or a list")
}

// readInputTemplate finds the gog:"input" tag on a field of the item type.
// The tag lives on an entity field, not on ecs.MetaTag: GONE lowering rewrites
// the MetaTag tag and keeps only its ecs options.
func readInputTemplate(named *types.Named) (*inputTemplate, error) {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, fmt.Errorf("%s is not a struct", named.Obj().Name())
	}
	for i := 0; i < st.NumFields(); i++ {
		value, ok, err := codegen.LookupTag(st.Tag(i), "gog")
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(value), "input:")
		if !ok {
			continue
		}
		tmpl, err := parseInputTemplate(strings.TrimSpace(rest))
		if tmpl != nil {
			tmpl.pos = st.Field(i).Pos()
		}
		return tmpl, err
	}
	return nil, nil
}

// signatureKey is a method signature without parameter names and package
// aliases: func(input.DragPhase, vector2.Float32) bool. gogen-gog matched the
// func(...) keys of an item template the same way.
func signatureKey(fn *types.Func) string {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return ""
	}
	q := func(p *types.Package) string {
		if p == fn.Pkg() {
			return ""
		}
		return p.Name()
	}
	var b strings.Builder
	b.WriteString("func(")
	for i := 0; i < sig.Params().Len(); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(types.TypeString(sig.Params().At(i).Type(), q))
	}
	b.WriteString(")")
	results := sig.Results()
	switch results.Len() {
	case 0:
	case 1:
		b.WriteString(" ")
		b.WriteString(types.TypeString(results.At(0).Type(), q))
	default:
		b.WriteString(" (")
		for i := 0; i < results.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(types.TypeString(results.At(i).Type(), q))
		}
		b.WriteString(")")
	}
	return b.String()
}

// normalizeSignature drops the parameter names from an item template's
// func(...) key, so `func(phase input.DragPhase, xy vector2.Float32) bool`
// matches a method whose parameters are named differently.
func normalizeSignature(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "func(") {
		return s
	}
	open := strings.Index(s, "(")
	depth := 0
	close := -1
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				close = i
			}
		}
		if close >= 0 {
			break
		}
	}
	if close < 0 {
		return s
	}
	params := splitSignatureParams(s[open+1 : close])
	typesOnly := make([]string, 0, len(params))
	for _, p := range params {
		typesOnly = append(typesOnly, paramType(p))
	}
	out := "func(" + strings.Join(typesOnly, ", ") + ")"
	if rest := strings.TrimSpace(s[close+1:]); rest != "" {
		out += " " + rest
	}
	return out
}

func splitSignatureParams(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(s[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func paramType(p string) string {
	fields := strings.Fields(p)
	if len(fields) < 2 {
		return strings.TrimSpace(p)
	}
	// A name is a single identifier; a type contains a dot, a bracket or is a
	// keyword/builtin. `phase input.DragPhase` -> input.DragPhase,
	// `wheel float32` -> float32.
	name := fields[0]
	if strings.ContainsAny(name, ".[]*~") {
		return strings.TrimSpace(p)
	}
	if len(fields) == 2 {
		return fields[1]
	}
	return strings.TrimSpace(strings.TrimPrefix(p, name))
}

var templatePlaceholder = regexp.MustCompile(`\$\{([^}]*)\}`)

// renderTemplate substitutes ${name} with the DSL value. It passes the text of
// the template and the values through text and value. The whole template fails
// if a placeholder has no value, so a list of templates works as a list of
// alternatives.
func renderTemplate(tmpl string, props *tagNode, text, value func(string) string) (string, bool) {
	places := templatePlaceholder.FindAllStringSubmatchIndex(tmpl, -1)
	for _, m := range places {
		if _, ok := props.get(tmpl[m[2]:m[3]]); !ok {
			return "", false
		}
	}
	var b strings.Builder
	end := 0
	for _, m := range places {
		b.WriteString(text(tmpl[end:m[0]]))
		b.WriteString(value(renderValue(props.at(tmpl[m[2]:m[3]]))))
		end = m[1]
	}
	b.WriteString(text(tmpl[end:]))
	return b.String(), true
}

// renderValue turns a DSL value into Go source. Arrays become composite
// literals with commas ({a, b}).
func renderValue(v *tagNode) string {
	if v.kind != tagList {
		return v.str
	}
	parts := make([]string, 0, len(v.list))
	for _, e := range v.list {
		parts = append(parts, renderValue(e))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// inputType is one resolved item type with its template.
type inputType struct {
	named *types.Named
	pkg   *types.Package
	tmpl  *inputTemplate
}

// resolveInputType finds the type named by a DSL item (KeyInputEntity, ...)
// in pkg, the package of the method with the tag, or its imports. Imported
// types are the normal case: the engine's input package is one of the imports.
func resolveInputType(pkg *types.Package, imports []*types.Package, name string) (*types.Named, *types.Package, bool) {
	if obj := pkg.Scope().Lookup(name); obj != nil {
		if tn, ok := obj.(*types.TypeName); ok && !tn.IsAlias() {
			if named, ok := tn.Type().(*types.Named); ok {
				return named, pkg, true
			}
		}
	}
	var found *types.Named
	var foundPkg *types.Package
	for _, imp := range imports {
		obj := imp.Scope().Lookup(name)
		tn, ok := obj.(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		if found == nil {
			found, foundPkg = named, imp
			continue
		}
		// Prefer the package literally named input; two other candidates
		// would make the template ambiguous.
		if imp.Name() == "input" && foundPkg.Name() != "input" {
			found, foundPkg = named, imp
			continue
		}
		if foundPkg.Name() == "input" {
			continue
		}
		return nil, imp, false
	}
	return found, foundPkg, found != nil
}

// inputField returns the entity field that holds its input component.
func entityInputField(e *entity) (string, bool) {
	for _, f := range e.fields {
		c := component(f.typ)
		if c == nil {
			continue
		}
		if hasMethod(c, "SelectInputScheme") && hasMethod(c, "EnableInputScheme") {
			return f.name, true
		}
	}
	return "", false
}

// inputGen is the state of one entity's input generation.
type inputGen struct {
	p     *printer
	e     *entity
	field string
	types map[string]*inputType
	// samePackage are the entity types of this package that get input
	// schemes in this same run: their generated methods are not in the
	// materialized view yet.
	samePackage map[*types.Named]bool

	inputPkg *types.Package
	ecsPkg   *types.Package
	rect2Pkg *types.Package
	rlPkg    *types.Package

	err error // the first one of expr and template
}

func (g *inputGen) qn(name string) string { return g.p.Name(g.inputPkg, name) }
func (g *inputGen) qEcs() string          { return g.p.Qualify(g.ecsPkg) }
func (g *inputGen) qRect2() string        { return g.p.Qualify(g.rect2Pkg) }

// typeRef names an item type: of the input package, or of the entity's own.
func (g *inputGen) typeRef(kind string) string {
	return g.p.Name(g.types[kind].pkg, kind)
}

// inputLocals are the names generated input code declares, which the
// expressions of a tag may use: s is the screen, i its input component. An
// import of the same name (import s "strings") is not meant there.
var inputLocals = []string{"s", "i", "o", "i_func", "inEntity", "used"}

// expr qualifies the packages in an expression of the tag of item's method.
func (g *inputGen) expr(item *inputItem, s string) string {
	var err error
	if g.inherited(item) {
		s, err = item.source.expr(g.p, item.pos, s)
	} else {
		s, err = g.p.resolveMarks(markNames(s, item.pos, inputLocals...))
	}
	if err != nil && g.err == nil {
		g.err = codegen.Errorf(item.pos, "%s.%s: %v", g.e.name, item.Fn, err)
	}
	return s
}

// template qualifies the packages in the text of a template of item's type.
// One of another package has no files here: a name there is input, rl, or a
// package that the type's package or the input package imports.
func (g *inputGen) template(item *inputItem, s string) string {
	t := g.types[item.Kind]
	if t.pkg == g.p.Pkg() {
		if t.pkg != g.inputPkg {
			own, err := g.p.resolveMarks(markNames(s, t.tmpl.pos, inputLocals...))
			if err != nil && g.err == nil {
				g.err = codegen.Errorf(t.tmpl.pos, "%s: %v", item.Kind, err)
			}
			return own
		}
	}
	return replaceNames(s, func(name string, selector bool) string {
		if !selector || slices.Contains(inputLocals, name) {
			return name
		}
		var pkg *types.Package
		switch name {
		case "input":
			pkg = g.inputPkg
		case "rl":
			pkg = g.rlPkg
		default:
			if pkg = findImportByName(t.pkg, name); pkg == nil {
				pkg = findImportByName(g.inputPkg, name)
			}
		}
		switch pkg {
		case nil:
			return name
		case g.p.Pkg():
			return ""
		}
		return g.p.Qualify(pkg)
	})
}

// render renders the first of the templates that item has the values for.
func (g *inputGen) render(templates []string, item *inputItem) (string, bool) {
	for _, tmpl := range templates {
		out, ok := renderTemplate(tmpl, item.Props,
			func(s string) string { return g.template(item, s) },
			func(s string) string { return g.expr(item, s) })
		if ok {
			return out, true
		}
	}
	return "", false
}

// generateInput emits CreateInputScheme/Select/Enable/Disable and one scheme
// type per platform for an entity.
func generateInput(p *printer, b *strings.Builder, e *entity, spec *inputSpec, samePackage map[*types.Named]bool) error {
	field, ok := entityInputField(e)
	if !ok {
		return codegen.Errorf(e.typ.Obj().Pos(), "%s: gog input requires an input component with SelectInputScheme/EnableInputScheme", e.name)
	}
	g := &inputGen{p: p, e: e, field: field, types: map[string]*inputType{}, samePackage: samePackage}
	schemeNames := slices.Sorted(maps.Keys(spec.Schemes))
	var sources *inputSource // of any item
	for _, name := range schemeNames {
		scheme := spec.Schemes[name]
		for i := range scheme.Items {
			item := &scheme.Items[i]
			if strings.HasPrefix(item.Kind, "_") {
				continue // switched off
			}
			from, imports := e.pkg, e.pkg.Imports()
			if g.inherited(item) {
				from, imports = item.source.packages()
				if from == nil {
					return codegen.Errorf(e.typ.Obj().Pos(), "%s: gog input: cannot import %s, which declares %s", e.name, item.source.path, item.Fn)
				}
				for _, name := range []string{item.Fn, item.Kind} {
					if !token.IsExported(name) {
						return codegen.Errorf(item.pos, "%s inherits the gog input of %s from package %s and cannot use %s, which is not exported", e.name, item.Fn, item.source.path, name)
					}
				}
			}
			named, pkg, found := resolveInputType(from, imports, item.Kind)
			if known := g.types[item.Kind]; found && known != nil {
				if inputTypeKey(known.named) != inputTypeKey(named) {
					return codegen.Errorf(item.pos, "%s.%s: gog input: %s: %s is a type of %s here and of %s in another method",
						e.name, item.Fn, item.Name, item.Kind, pkg.Path(), known.pkg.Path())
				}
				continue
			}
			if !found && pkg != nil {
				return codegen.Errorf(item.pos, "%s.%s: gog input: %s: more than one import has a type %s", e.name, item.Fn, item.Name, item.Kind)
			}
			if !found {
				return codegen.Errorf(item.pos, "%s.%s: gog input: %s: no input item type %s in the package or its imports; to switch the item off, write _%s",
					e.name, item.Fn, item.Name, item.Kind, item.Kind)
			}
			tmpl, err := readInputTemplate(named)
			if err != nil {
				return codegen.Errorf(item.pos, "%s.%s: %s: %v", e.name, item.Fn, item.Kind, err)
			}
			if tmpl == nil {
				return codegen.Errorf(item.pos, "%s.%s: gog input: %s: %s is not an input item type: none of its fields has a gog:\"input: {...}\" tag",
					e.name, item.Fn, item.Name, item.Kind)
			}
			if err := checkTemplate(named, tmpl); err != nil {
				return err
			}
			g.types[item.Kind] = &inputType{named: named, pkg: pkg, tmpl: tmpl}
			sources = cmp.Or(sources, item.source)
		}
	}
	g.inputPkg = sources.complete(g.findInputPkg(field))
	if g.inputPkg == nil {
		return codegen.Errorf(e.typ.Obj().Pos(), "%s: cannot find the input package (item type or input component)", e.name)
	}
	g.ecsPkg = findEcs(e.pkg)
	if g.ecsPkg == nil {
		return codegen.Errorf(e.typ.Obj().Pos(), "%s: cannot find the ecs package", e.name)
	}
	g.rect2Pkg = findImportByName(g.inputPkg, "rect2")
	if g.rect2Pkg == nil {
		return codegen.Errorf(e.typ.Obj().Pos(), "%s: the input package does not import rect2", e.name)
	}
	g.rlPkg = findRaylib(g.inputPkg, e.pkg)
	if g.rlPkg == nil {
		return codegen.Errorf(e.typ.Obj().Pos(), "%s: cannot find the raylib package for Keys", e.name)
	}

	// CreateInputScheme, Select/Enable/Disable.
	schemes := make([]*schemeGen, len(schemeNames))
	for i, name := range schemeNames {
		s, err := g.newScheme(spec.Schemes[name])
		if err != nil {
			return err
		}
		schemes[i] = s
	}
	// A method the user declared is not generated; it may use the scheme
	// types (R107).
	if p.newMethod(e.typ, "CreateInputScheme") {
		fmt.Fprintf(b, "\nfunc (s %s) CreateInputScheme(name string) %s {\n\tswitch name {\n", e.name, g.qn("InputScheme"))
		for _, name := range schemeNames {
			if name == "default" {
				continue
			}
			fmt.Fprintf(b, "\tcase %q:\n\t\treturn &%s{\n\t\t\tBaseInputScheme: %s(name, %s.MakeRef[%s](s.Id)),\n\t\t}\n",
				name, p.Name(nil, inputSchemeType(e, name)), g.qn("MakeBaseInputScheme"), g.qEcs(), p.TypeString(e.typ))
		}
		fmt.Fprintf(b, "\t}\n\treturn &%s{\n\t\tBaseInputScheme: %s(name, %s.MakeRef[%s](s.Id)),\n\t}\n}\n",
			p.Name(nil, inputSchemeType(e, "default")), g.qn("MakeBaseInputScheme"), g.qEcs(), p.TypeString(e.typ))
	}

	extra, err := g.additionalInput()
	if err != nil {
		return err
	}
	for _, method := range inputMethods {
		if !p.newMethod(e.typ, method) {
			continue
		}
		param, arg := "", ""
		if method == "SelectInputScheme" {
			param, arg = "name string", "s.CreateInputScheme(name)"
		}
		fmt.Fprintf(b, "\nfunc (s %s) %s(%s) {\n\ts.%s.%s(%s)\n", e.name, method, param, field, method, arg)
		writeInputCascade(g, b, e, method)
		extra.write(g, b, method)
		b.WriteString("}\n")
	}

	if err := g.writeGroups(b, schemes); err != nil {
		return err
	}
	for _, s := range schemes {
		generateInputScheme(g, b, s)
	}
	return g.err
}

func inputGroupConst(e *entity, group string) string {
	return e.name + "InputGroup_" + exportName(group)
}

// writeGroups declares a constant for each group of the entity: a misspelled
// name in LoadGroups does not compile.
func (g *inputGen) writeGroups(b *strings.Builder, schemes []*schemeGen) error {
	first := map[string]*inputItem{}
	for _, s := range schemes {
		for i := range s.Items {
			if item := &s.Items[i]; item.Group != "" && first[item.Group] == nil {
				first[item.Group] = item
			}
		}
	}
	if len(first) == 0 {
		return nil
	}
	b.WriteString("\nconst (\n")
	for _, group := range slices.Sorted(maps.Keys(first)) {
		item := first[group]
		if g.inputPkg.Scope().Lookup("Group") == nil {
			return codegen.Errorf(item.pos, "%s.%s: gog input: .group: package %s has no type Group", g.e.name, item.Fn, g.inputPkg.Path())
		}
		name := inputGroupConst(g.e, group)
		if err := g.p.Names.Declare(name, g.e.name+" input group "+strconv.Quote(group)); err != nil {
			return codegen.Errorf(item.pos, "%v", err)
		}
		fmt.Fprintf(b, "\t%s %s = %q\n", name, g.qn("Group"), group)
	}
	b.WriteString(")\n")
	return nil
}

// condition is the Go condition to build the triggers of item, or "".
func (g *inputGen) condition(item *inputItem) string {
	cond := ""
	if item.Condition != "" {
		cond = g.expr(item, item.Condition)
	}
	if item.Group == "" {
		return cond
	}
	loaded := fmt.Sprintf("s.%s.HasGroup(%s)", g.field, g.p.Name(nil, inputGroupConst(g.e, item.Group)))
	if cond == "" {
		return loaded
	}
	return loaded + " && (" + cond + ")"
}

func (g *inputGen) findInputPkg(field string) *types.Package {
	for _, f := range g.e.fields {
		if f.name != field {
			continue
		}
		if pkg := inputComponentPkg(f.typ, 0); pkg != nil {
			return pkg
		}
	}
	for _, imp := range g.e.pkg.Imports() {
		if imp.Name() == "input" {
			return imp
		}
	}
	return nil
}

// inputComponentPkg finds the package of input.InputSchemeComponent in a
// component, through embedded components.
func inputComponentPkg(t types.Type, depth int) *types.Package {
	if depth > 8 {
		return nil
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	if named.Obj().Name() == "InputSchemeComponent" {
		return named.Obj().Pkg()
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	for i := 0; i < st.NumFields(); i++ {
		if pkg := inputComponentPkg(st.Field(i).Type(), depth+1); pkg != nil {
			return pkg
		}
	}
	return nil
}

func findImportByName(pkg *types.Package, name string) *types.Package {
	for _, imp := range pkg.Imports() {
		if imp.Name() == name {
			return imp
		}
	}
	return nil
}

func findRaylib(pkgs ...*types.Package) *types.Package {
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports() {
			if imp.Name() == "raylib" || strings.HasSuffix(imp.Path(), "/raylib-go/raylib") {
				return imp
			}
		}
	}
	return nil
}

// checkTemplate checks that the item type has the components that the groups
// of its template fill.
func checkTemplate(named *types.Named, tmpl *inputTemplate) error {
	for _, group := range tmpl.Groups {
		f, ok := structField(named, group.Field)
		if ok {
			_, ok = f.typ.Underlying().(*types.Pointer)
		}
		if !ok {
			return codegen.Errorf(tmpl.pos, "input template %s: %s has no component %s", group.Field, named.Obj().Name(), group.Field)
		}
	}
	return nil
}

// inputTrigger is one generated trigger field of a scheme.
type inputTrigger struct {
	Field string // the name of the field
	Kind  string
	Type  *inputType
	Item  *inputItem
}

// schemeGen is a scheme to generate: its type and its triggers in the order
// of their items.
type schemeGen struct {
	*inputScheme
	typeName string
	triggers []*inputTrigger
	byName   map[string]*inputTrigger // trigger name -> trigger
}

// newScheme chooses the names of a scheme and checks its items. Items of one
// trigger share a field (gogen-gog kept one field per name).
func (g *inputGen) newScheme(scheme *inputScheme) (*schemeGen, error) {
	s := &schemeGen{inputScheme: scheme, typeName: inputSchemeType(g.e, scheme.Name), byName: map[string]*inputTrigger{}}
	pos := g.e.typ.Obj().Pos()
	if len(scheme.Items) != 0 {
		pos = scheme.Items[0].pos
	}
	if !token.IsIdentifier(s.typeName) {
		return nil, codegen.Errorf(pos, "%s: gog input: the scheme name %q is not an identifier", g.e.name, scheme.Name)
	}
	if err := g.p.Names.Declare(s.typeName, g.e.name+" input scheme "+strconv.Quote(scheme.Name)); err != nil {
		return nil, codegen.Errorf(pos, "%v", err)
	}
	fields := g.schemeMembers()
	for i := range scheme.Items {
		item := &scheme.Items[i]
		t := g.types[item.Kind]
		if t == nil {
			continue
		}
		where := g.e.name + "." + item.Fn + ": gog input: " + item.Name
		if err := checkHandler(t, item); err != nil {
			return nil, codegen.Errorf(item.pos, "%s: %v", where, err)
		}
		if bound, ok := item.Props.get("bound"); ok && bound.kind != tagScalar {
			return nil, codegen.Errorf(item.pos, "%s: bound: expected an expression", where)
		}
		prev, ok := s.byName[item.Name]
		if !ok {
			if !token.IsIdentifier(exportName(item.Name)) {
				return nil, codegen.Errorf(item.pos, "%s: the trigger name is not an identifier", where)
			}
			tr := &inputTrigger{Field: fields.Fresh("", exportName(item.Name), "_"), Kind: item.Kind, Type: t, Item: item}
			s.byName[item.Name] = tr
			s.triggers = append(s.triggers, tr)
			continue
		}
		if prev.Kind != item.Kind {
			return nil, codegen.Errorf(item.pos, "%s: %s has the trigger with type %s, not %s", where, prev.Item.Fn, prev.Kind, item.Kind)
		}
		// Layout sets one bound, whatever branch is on.
		if bound, ok := item.Props.get("bound"); ok {
			first, ok := prev.Item.Props.get("bound")
			if !ok {
				return nil, codegen.Errorf(item.pos, "%s: bound: %s has the trigger without a bound; all its branches have one", where, prev.Item.Fn)
			}
			if first.str != bound.str {
				return nil, codegen.Errorf(item.pos, "%s: bound: %s has the trigger with bound %s, not %s; all its branches have one", where, prev.Item.Fn, first.str, bound.str)
			}
		}
	}
	return s, nil
}

// checkHandler reports a handler whose signature the item type does not take:
// its callbacks would stay unset.
func checkHandler(t *inputType, item *inputItem) error {
	var sigs []string
	for _, group := range t.tmpl.Groups {
		if _, ok := matchFunc(group.Funcs, item.Sig); ok {
			return nil
		}
		for _, f := range group.Funcs {
			sigs = append(sigs, f.Sig)
		}
	}
	if len(sigs) == 0 {
		return nil
	}
	return fmt.Errorf("the method is %s, but %s takes %s", item.Sig, item.Kind, strings.Join(sigs, " or "))
}

func generateInputScheme(g *inputGen, b *strings.Builder, scheme *schemeGen) {
	fields := scheme.triggers
	name := scheme.typeName
	ecsQ := g.qEcs()
	fmt.Fprintf(b, "\ntype %s struct {\n\t%s[%s]\n", name, g.qn("BaseInputScheme"), g.e.name)
	for _, f := range fields {
		fmt.Fprintf(b, "\t%s %s.Ref[%s]\n", f.Field, ecsQ, g.typeRef(f.Kind))
	}
	b.WriteString("}\n")

	fmt.Fprintf(b, "\nvar _ %s = (*%s)(nil)\n", g.qn("InputScheme"), name)
	fmt.Fprintf(b, "\nfunc (o *%s) Init() {}\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Prepare() { o.Rebuild() }\n", name)
	writeInputKeys(g, b, name, fields)
	writeInputLayout(g, b, name, fields)
	writeInputDispose(b, name, fields)
	fmt.Fprintf(b, "\nfunc (o *%s) Rebuild() { o.Build() }\n", name)
	writeInputBuild(g, b, scheme)
}

func keyGroup(t *inputTemplate) (string, *inputField) {
	for _, group := range t.Groups {
		if group.Layout != "" {
			continue
		}
		for _, f := range group.Fields {
			if f.Name == "Key" {
				return group.Field, f
			}
		}
	}
	return "", nil
}

func writeInputKeys(g *inputGen, b *strings.Builder, name string, fields []*inputTrigger) {
	rlQ := g.p.Qualify(g.rlPkg)
	fmt.Fprintf(b, "\nfunc (o *%s) Keys() map[%s.UnifiedKeyType]struct{} {\n\tkeys := map[%s.UnifiedKeyType]struct{}{}\n", name, rlQ, rlQ)
	for _, f := range fields {
		group, _ := keyGroup(f.Type.tmpl)
		if group == "" {
			continue
		}
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\tfor _, k := range o.%s.Get().%s.Key {\n\t\t\tkeys[k] = struct{}{}\n\t\t}\n\t}\n",
			f.Field, f.Field, group)
	}
	b.WriteString("\treturn keys\n}\n")
}

func writeInputLayout(g *inputGen, b *strings.Builder, name string, fields []*inputTrigger) {
	rectQ := g.qRect2()
	fmt.Fprintf(b, "\nfunc (o *%s) Layout(rect %s.Float32) {\n\ts := o.Screen()\n\ti := s.%s\n\t_ = i\n\t_ = s\n", name, rectQ, g.field)
	for _, f := range fields {
		bound, ok := f.Item.Props.get("bound")
		if !ok {
			continue
		}
		for _, group := range f.Type.tmpl.Groups {
			if group.Layout == "" {
				continue
			}
			fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\to.%s.Get().%s.%s(%s)\n\t}\n",
				f.Field, f.Field, group.Field, group.Layout, g.expr(f.Item, bound.str))
		}
	}
	b.WriteString("}\n")
}

func writeInputDispose(b *strings.Builder, name string, fields []*inputTrigger) {
	fmt.Fprintf(b, "\nfunc (o *%s) Dispose() {\n", name)
	for _, f := range fields {
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\to.%s = o.%s.Dispose()\n\t}\n",
			f.Field, f.Field, f.Field)
	}
	b.WriteString("}\n")
}

func writeInputBuild(g *inputGen, b *strings.Builder, scheme *schemeGen) {
	fields := scheme.triggers
	ecsQ := g.qEcs()
	fmt.Fprintf(b, "\nfunc (o *%s) Build() {\n\ts := o.Screen()\n\t_ = s\n", scheme.typeName)
	if len(fields) > 0 {
		fmt.Fprintf(b, "\tused := map[%s.Id]struct{}{}\n\t_ = used\n", ecsQ)
	}
	// Every item, including the repeated names of .enabled branches.
	for i := range scheme.Items {
		item := &scheme.Items[i]
		if g.types[item.Kind] == nil {
			continue
		}
		field := scheme.byName[item.Name].Field
		if cond := g.condition(item); cond != "" {
			fmt.Fprintf(b, "\tif %s {\n", cond)
			writeInputItem(g, b, "\t\t", item, field)
			b.WriteString("\t}\n")
		} else {
			b.WriteString("\t{\n")
			writeInputItem(g, b, "\t\t", item, field)
			b.WriteString("\t}\n")
		}
	}
	// Triggers whose condition turned false (or that are gone) are disposed of.
	for _, f := range fields {
		field := f.Field
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\tif _, ok := used[o.%s.Id]; !ok {\n\t\t\to.%s = o.%s.Dispose()\n\t\t}\n\t}\n",
			field, field, field, field)
	}
	b.WriteString("}\n")
}

func writeInputItem(g *inputGen, b *strings.Builder, indent string, item *inputItem, field string) {
	t := g.types[item.Kind]
	ecsQ := g.qEcs()
	typeRef := g.typeRef(item.Kind)
	alloc := fmt.Sprintf("%s(%s(%s()))", g.p.Name(t.pkg, "New"+item.Kind), g.p.Name(t.pkg, item.Kind+"StorageInOrCreate"), g.qn("World"))
	fmt.Fprintf(b, "%svar inEntity %s\n", indent, typeRef)
	fmt.Fprintf(b, "%sif o.%s.IsValid() {\n%s\tinEntity = o.%s.Get()\n%s} else {\n%s\tinEntity = %s\n%s}\n",
		indent, field, indent, field, indent, indent, alloc, indent)
	fmt.Fprintf(b, "%so.%s = %s.MakeRef[%s](inEntity.Id)\n", indent, field, ecsQ, typeRef)
	fmt.Fprintf(b, "%sused[inEntity.Id] = struct{}{}\n", indent)
	fmt.Fprintf(b, "%si_func := s.%s\n%s_ = i_func\n", indent, item.Fn, indent)
	for _, group := range t.tmpl.Groups {
		writeInputGroup(g, b, indent, item, group)
	}
}

func writeInputGroup(g *inputGen, b *strings.Builder, indent string, item *inputItem, group *inputGroup) {
	field, _ := structField(g.types[item.Kind].named, group.Field)
	ptr := field.typ.Underlying().(*types.Pointer)
	fmt.Fprintf(b, "%s{\n%si := inEntity.%s\n", indent, indent, group.Field)
	// What another branch of the trigger set is gone (R108).
	fmt.Fprintf(b, "%s*i = %s{}\n", indent, g.p.TypeString(ptr.Elem()))
	if self := selfFieldName(field.typ); self != "" {
		// A component may embed its dispatch interface with ecs:"self".
		// Point it at the concrete component again (the outermost one, so
		// its DragSourceWithStart/Delta overrides still run).
		fmt.Fprintf(b, "%si.%s = i\n", indent, self)
	}
	if group.Layout == "" {
		for _, f := range group.Fields {
			if expr, ok := g.render(f.Templates, item); ok {
				fmt.Fprintf(b, "%si.%s = %s\n", indent, f.Name, expr)
			}
		}
	}
	if group.Layout == "" && len(group.Funcs) > 0 {
		if funcs, ok := matchFunc(group.Funcs, item.Sig); ok {
			for _, f := range funcs {
				if expr, ok := g.render(f.Templates, item); ok {
					fmt.Fprintf(b, "%si.%s = %s\n", indent, f.Name, expr)
				}
			}
		}
	}
	fmt.Fprintf(b, "%s}\n", indent)
}

func matchFunc(funcs []*inputFunc, sig string) ([]*inputField, bool) {
	for _, f := range funcs {
		if f.Sig == normalizeSignature(sig) {
			return f.Fields, true
		}
	}
	return nil, false
}

// selfFieldName returns the name of the ecs:"self" field reachable through
// embedded structs of t, or "" when it has none.
func selfFieldName(t types.Type) string {
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	for i := 0; i < st.NumFields(); i++ {
		if codegen.EcsTagHas(st.Tag(i), "self") {
			return st.Field(i).Name()
		}
		if f := st.Field(i); f.Embedded() {
			if name := selfFieldName(f.Type()); name != "" {
				return name
			}
		}
	}
	return ""
}

func structField(named *types.Named, name string) (*field, bool) {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Name() == name {
			return &field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), pos: f.Pos(), embedded: f.Embedded()}, true
		}
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		if base, ok := f.Type().(*types.Named); ok {
			if out, ok := structField(base, name); ok {
				return out, true
			}
		}
	}
	return nil, false
}

func inputSchemeType(e *entity, scheme string) string {
	return e.name + "InputScheme_" + exportName(scheme)
}

// writeInputCascade selects the same scheme on the entity's owned children
// that have an input component, as gogen-gog did.
func writeInputCascade(g *inputGen, b *strings.Builder, e *entity, method string) {
	// The children are fields of the entity's components, or elements of the
	// lists there; only one level is generated here, the child's own
	// Select/Enable/Disable continue.
	for _, f := range e.fields {
		ct := f.typ
		if ptr, ok := ct.Underlying().(*types.Pointer); ok {
			ct = ptr.Elem()
		}
		c, ok := ct.(*types.Named)
		if !ok || c.Obj().Pkg() != e.pkg {
			continue
		}
		st, ok := c.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < st.NumFields(); i++ {
			// What a reference field holds, alone or in a list, belongs to
			// another entity, which switches its input. A child's reference to
			// its parent would also make the cascade endless (D129).
			if isReferenceTag(st.Tag(i)) {
				continue
			}
			sf := st.Field(i)
			elem, list := sf.Type(), false
			switch t := elem.Underlying().(type) {
			case *types.Slice:
				elem, list = t.Elem(), true
			case *types.Array:
				elem, list = t.Elem(), true
			}
			target, ref := refTarget(elem)
			if target == nil {
				continue
			}
			if !g.hasInput(target) {
				continue
			}
			arg := "()"
			if method == "SelectInputScheme" {
				arg = "(name)"
			}
			// The child may not be there: not made yet, or released.
			switch {
			case list && ref:
				fmt.Fprintf(b, "\tfor _, c := range s.%s.%s {\n%s\t}\n", f.name, sf.Name(), g.refInputCall("\t\t", "c", target, method))
			case list:
				fmt.Fprintf(b, "\tfor _, c := range s.%s.%s {\n\t\tif c != nil {\n\t\t\tc.%s%s\n\t\t}\n\t}\n", f.name, sf.Name(), method, arg)
			case ref:
				b.WriteString(g.refInputCall("\t", "s."+f.name+"."+sf.Name(), target, method))
			default:
				fmt.Fprintf(b, "\tif c := s.%s.%s; c != nil {\n\t\tc.%s%s\n\t}\n", f.name, sf.Name(), method, arg)
			}
		}
	}
}

// refInputCall calls an input method of the entity that ref, an ecs.Ref[target],
// refers to, if it is there. The method is that of the entity itself, also if
// target is a base of it: the scheme of the base has no triggers of the derived
// entity (D144).
func (g *inputGen) refInputCall(indent, ref string, target *types.Named, method string) string {
	params, arg := "()", "()"
	if method == "SelectInputScheme" {
		params, arg = "(name string)", "(name)"
	}
	// A method the user wrote may return something.
	if fn := methodOf(target, method); fn != nil {
		if res := fn.Type().(*types.Signature).Results(); res.Len() != 0 {
			sig := types.NewSignatureType(nil, nil, nil, nil, res, false)
			params += strings.TrimPrefix(g.p.TypeString(sig), "func()")
		}
	}
	return fmt.Sprintf("%[1]sif e, ok := %[2]s.Interface[interface{ %[3]s%[4]s }](%[5]s.Id); ok && %[5]s.IsValid() {\n%[1]s\te.%[3]s%[6]s\n%[1]s}\n",
		indent, g.qEcs(), method, params, ref, arg)
}

// additionalInputHook is the method an entity declares to add input children
// the cascade cannot find: gogen-gog's AdditionalInputEntites.
const additionalInputHook = "AdditionalInputEntites"

// additionalInput is an entity's AdditionalInputEntites hook: the generated
// Select/Enable/DisableInputScheme pass the same call to each value it yields.
type additionalInput struct {
	target  *types.Named    // T, if the hook yields ecs.Ref[T]: skip invalid refs
	methods map[string]bool // the input methods the yielded value has
}

// additionalInput reads the entity's AdditionalInputEntites hook, if any.
//
// gogen-gog's hook yielded ecs.Id and looked each id up through
// ecs.Interface. An id does not say that its entity has an input scheme, and
// one without would drop out of the cascade silently (D91), so the hook
// yields ecs.Ref[T] of an entity with an input scheme, or any value
// with Select/Enable/DisableInputScheme methods (an interface such as the
// engine's InputSchemeSelector/InputScehemeController). Only the methods the
// value has are called, as the original called only the interfaces the
// entity implemented.
func (g *inputGen) additionalInput() (*additionalInput, error) {
	fn := methodOf(g.e.typ, additionalInputHook)
	if fn == nil {
		return nil, nil
	}
	bad := func(format string, args ...any) error {
		return codegen.Errorf(fn.Pos(), "%s.%s: %s", g.e.name, additionalInputHook, fmt.Sprintf(format, args...))
	}
	sig := fn.Type().(*types.Signature)
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return nil, bad("must be func() iter.Seq[T]")
	}
	elem, ok := seqElem(sig.Results().At(0).Type())
	if !ok {
		return nil, bad("must return iter.Seq[T], not %s", sig.Results().At(0).Type())
	}
	if named, ok := elem.(*types.Named); ok && named.Obj().Name() == "Id" &&
		named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "ecs" {
		return nil, bad("yields ecs.Id, which does not say that the entity has an input scheme (D91); yield ecs.Ref[T] or a value with the input scheme methods")
	}
	h := &additionalInput{methods: map[string]bool{}}
	if target, ref := refTarget(elem); target != nil && ref {
		if !g.hasInput(target) {
			return nil, bad("yields ecs.Ref[%s], which has no input scheme", target.Obj().Name())
		}
		h.target = target
		for _, m := range inputMethods {
			h.methods[m] = true
		}
		return h, nil
	}
	// A same-package entity's input methods are generated in this run, so the
	// materialized view does not have them yet.
	named, _ := elem.(*types.Named)
	sameEntity := named != nil && named.Obj().Pkg() == g.e.pkg && g.samePackage[named]
	for _, m := range inputMethods {
		h.methods[m] = sameEntity || hasMethod(elem, m)
	}
	if !h.methods["SelectInputScheme"] && !h.methods["EnableInputScheme"] && !h.methods["DisableInputScheme"] {
		return nil, bad("yields %s, which has none of SelectInputScheme/EnableInputScheme/DisableInputScheme", elem)
	}
	return h, nil
}

var inputMethods = []string{"SelectInputScheme", "EnableInputScheme", "DisableInputScheme"}

// write emits the loop over the hook for one of the input methods.
func (h *additionalInput) write(g *inputGen, b *strings.Builder, method string) {
	if h == nil || !h.methods[method] {
		return
	}
	arg := "()"
	if method == "SelectInputScheme" {
		arg = "(name)"
	}
	fmt.Fprintf(b, "\tfor c := range s.%s() {\n", additionalInputHook)
	if h.target != nil {
		b.WriteString(g.refInputCall("\t\t", "c", h.target, method))
	} else {
		fmt.Fprintf(b, "\t\tc.%s%s\n", method, arg)
	}
	b.WriteString("\t}\n")
}

// seqElem returns T of iter.Seq[T] or of func(yield func(T) bool).
func seqElem(t types.Type) (types.Type, bool) {
	sig, ok := t.Underlying().(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 0 {
		return nil, false
	}
	yield, ok := sig.Params().At(0).Type().Underlying().(*types.Signature)
	if !ok || yield.Params().Len() != 1 || yield.Results().Len() != 1 {
		return nil, false
	}
	if r, ok := yield.Results().At(0).Type().Underlying().(*types.Basic); !ok || r.Kind() != types.Bool {
		return nil, false
	}
	return yield.Params().At(0).Type(), true
}

// refTarget returns the entity type behind ecs.Ref[T] or *T.
func refTarget(t types.Type) (*types.Named, bool) {
	if named, ok := t.(*types.Named); ok && named.Obj().Name() == "Ref" && named.TypeArgs().Len() == 1 {
		if target, ok := named.TypeArgs().At(0).(*types.Named); ok {
			return target, true
		}
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		if target, ok := ptr.Elem().(*types.Named); ok {
			return target, false
		}
	}
	return nil, false
}

// hasInput reports whether a type has an input component. Imported entities
// are checked structurally; same-package entities are checked by their
// generated methods (the materialized view has no generated code).
func (g *inputGen) hasInput(t *types.Named) bool {
	if t.Obj().Pkg() == g.e.pkg {
		return g.samePackage[t]
	}
	return hasMethod(t, "SelectInputScheme") && hasMethod(t, "EnableInputScheme")
}

// schemeMethods are the methods of a generated scheme type.
var schemeMethods = []string{"Init", "Prepare", "Keys", "Layout", "Dispose", "Rebuild", "Build"}

// schemeMembers returns the names that a scheme has besides its triggers: its
// embedded base, its methods and those that InputScheme needs. The field of a
// trigger with such a name gets "_" after it (trigger build is the field
// Build_, R102).
func (g *inputGen) schemeMembers() *codegen.Names {
	names := codegen.LocalNames("BaseInputScheme", "Screen")
	for _, m := range schemeMethods {
		names.Take(m, "a method")
	}
	if tn, ok := g.inputPkg.Scope().Lookup("InputScheme").(*types.TypeName); ok {
		if iface, ok := tn.Type().Underlying().(*types.Interface); ok {
			for m := range iface.Methods() {
				names.Take(m.Name(), "a method")
			}
		}
	}
	return names
}

func exportName(s string) string {
	if s == "" {
		return "Item"
	}
	return codegen.UpperFirst(s)
}
