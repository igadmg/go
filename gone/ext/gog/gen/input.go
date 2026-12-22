// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gone.ext/sdk"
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
}

type inputScheme struct {
	Name  string
	Items []inputItem
}

type inputItem struct {
	Name      string
	Kind      string
	Props     map[string]any
	Fn        string
	Sig       string
	Condition string
	pos       token.Pos // of the method: its file gives the names in the tag
}

// collectInputs finds input doc tags on entity methods. Items with the same
// trigger name are kept: .enabled branches of one trigger are several
// assignments to the same field, as in gogen-gog.
func collectInputs(pkg *toolsPackage, entities []*entity) map[*entity]*inputSpec {
	if pkg == nil || pkg.TypesInfo == nil {
		return nil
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
			raw, ok := inputTag(fd)
			if !ok {
				continue
			}
			spec, err := parseInput(raw)
			if err != nil {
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
					item.pos = fd.Pos()
					item.Condition = spec.Condition
					out[e].Schemes[name].Items = append(out[e].Schemes[name].Items, item)
				}
			}
		}
	}
	return out
}

// inputTag extracts the value of gog:"input: ..." from a func doc comment.
func inputTag(fd *ast.FuncDecl) (string, bool) {
	if fd.Doc == nil {
		return "", false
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
	s := b.String()
	const marker = `gog:"`
	i := strings.Index(s, marker)
	if i < 0 {
		return "", false
	}
	s = s[i+len(marker):]
	// The tag value is quoted; inner quoted strings use single quotes in the
	// DSL, so the next double quote ends it.
	for j := 0; j < len(s); j++ {
		if s[j] == '"' && (j == 0 || s[j-1] != '\\') {
			value := s[:j]
			if rest, ok := strings.CutPrefix(strings.TrimSpace(value), "input:"); ok {
				return strings.TrimSpace(rest), true
			}
			return "", false
		}
	}
	return "", false
}

func parseInput(raw string) (*inputSpec, error) {
	v, err := parseFlow(raw)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("input: expected a map")
	}
	spec := &inputSpec{Schemes: map[string]*inputScheme{}}
	if cond, ok := root[".enabled"].(string); ok {
		spec.Condition = cond
	}
	// item name -> scheme name -> definition
	items := map[string]map[string]any{}
	for name, raw := range root {
		if name == ".enabled" {
			continue
		}
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		items[name] = m
	}
	itemNames := make([]string, 0, len(items))
	for name := range items {
		itemNames = append(itemNames, name)
	}
	sort.Strings(itemNames)
	for _, itemName := range itemNames {
		schemes := items[itemName]
		schemeNames := make([]string, 0, len(schemes))
		for name := range schemes {
			schemeNames = append(schemeNames, name)
		}
		sort.Strings(schemeNames)
		for _, schemeName := range schemeNames {
			def := schemes[schemeName]
			def = resolveAlias(schemes, def, map[string]bool{})
			m, ok := def.(map[string]any)
			if !ok {
				continue
			}
			// A scheme with no items (`desktop: {}`) still exists: it gets a
			// type with no trigger fields and an empty Build. It must not fall
			// back to default just because no item binds it.
			if spec.Schemes[schemeName] == nil {
				spec.Schemes[schemeName] = &inputScheme{Name: schemeName}
			}
			if len(m) == 0 {
				continue
			}
			kinds := make([]string, 0, len(m))
			for k := range m {
				kinds = append(kinds, k)
			}
			sort.Strings(kinds)
			kind := kinds[0]
			props := map[string]any{}
			if pm, ok := m[kind].(map[string]any); ok {
				for k, v := range pm {
					props[k] = v
				}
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

func resolveAlias(schemes map[string]any, def any, seen map[string]bool) any {
	name, ok := def.(string)
	if !ok {
		return def
	}
	if seen[name] {
		return nil
	}
	seen[name] = true
	return resolveAlias(schemes, schemes[name], seen)
}

// parseFlow parses the YAML-like flow mapping used by gog input tags.
func parseFlow(s string) (any, error) {
	p := &flowParser{s: s}
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.s) {
		return nil, fmt.Errorf("input: trailing %q", p.s[p.i:])
	}
	return v, nil
}

type flowParser struct {
	s string
	i int
}

func (p *flowParser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r' || p.s[p.i] == ',') {
		p.i++
	}
}

func (p *flowParser) value() (any, error) {
	p.space()
	if p.i >= len(p.s) {
		return nil, fmt.Errorf("input: unexpected end")
	}
	switch p.s[p.i] {
	case '{':
		return p.object()
	case '[':
		return p.array()
	case '\'', '"':
		return p.quoted()
	default:
		return p.bare(), nil
	}
}

func (p *flowParser) object() (any, error) {
	p.i++ // {
	out := map[string]any{}
	for {
		p.space()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("input: unterminated object")
		}
		if p.s[p.i] == '}' {
			p.i++
			return out, nil
		}
		key, err := p.key()
		if err != nil {
			return nil, err
		}
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, fmt.Errorf("input: expected ':' after %q", key)
		}
		p.i++
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out[key] = v
		p.space()
	}
}

func (p *flowParser) array() (any, error) {
	p.i++
	var out []any
	for {
		p.space()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("input: unterminated array")
		}
		if p.s[p.i] == ']' {
			p.i++
			return out, nil
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

func (p *flowParser) key() (string, error) {
	p.space()
	if p.i >= len(p.s) {
		return "", fmt.Errorf("input: expected key")
	}
	if p.s[p.i] == '\'' || p.s[p.i] == '"' {
		v, err := p.quoted()
		if err != nil {
			return "", err
		}
		return v.(string), nil
	}
	start := p.i
	for p.i < len(p.s) && p.s[p.i] != ':' && p.s[p.i] != '}' {
		p.i++
	}
	return strings.TrimSpace(p.s[start:p.i]), nil
}

func (p *flowParser) quoted() (any, error) {
	quote := p.s[p.i]
	p.i++
	start := p.i
	for p.i < len(p.s) && p.s[p.i] != quote {
		p.i++
	}
	if p.i >= len(p.s) {
		return nil, fmt.Errorf("input: unterminated string")
	}
	v := p.s[start:p.i]
	p.i++
	return v, nil
}

func (p *flowParser) bare() any {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] != ',' && p.s[p.i] != '}' && p.s[p.i] != ']' && p.s[p.i] != '\n' {
		p.i++
	}
	v := strings.TrimSpace(p.s[start:p.i])
	if v == "true" {
		return true
	}
	if v == "false" {
		return false
	}
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	return v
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
	v, err := parseFlow(raw)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("input template: expected a map")
	}
	t := &inputTemplate{}
	for groupName, groupValue := range root {
		gm, ok := groupValue.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("input template %s: expected a map", groupName)
		}
		g := &inputGroup{Field: groupName}
		for name, value := range gm {
			if strings.HasPrefix(name, "func(") {
				fm, ok := value.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("input template %s.%s: expected a map", groupName, name)
				}
				f := &inputFunc{Sig: normalizeSignature(name)}
				for field, fv := range fm {
					templates, err := templateStrings(fv)
					if err != nil {
						return nil, fmt.Errorf("input template %s.%s.%s: %v", groupName, name, field, err)
					}
					f.Fields = append(f.Fields, &inputField{Name: field, Templates: templates})
				}
				sort.Slice(f.Fields, func(i, j int) bool { return f.Fields[i].Name < f.Fields[j].Name })
				g.Funcs = append(g.Funcs, f)
				continue
			}
			if strings.HasPrefix(name, ".") {
				g.Layout = name[1:]
				continue
			}
			templates, err := templateStrings(value)
			if err != nil {
				return nil, fmt.Errorf("input template %s.%s: %v", groupName, name, err)
			}
			g.Fields = append(g.Fields, &inputField{Name: name, Templates: templates})
		}
		sort.Slice(g.Fields, func(i, j int) bool { return g.Fields[i].Name < g.Fields[j].Name })
		sort.Slice(g.Funcs, func(i, j int) bool { return g.Funcs[i].Sig < g.Funcs[j].Sig })
		t.Groups = append(t.Groups, g)
	}
	sort.Slice(t.Groups, func(i, j int) bool { return t.Groups[i].Field < t.Groups[j].Field })
	return t, nil
}

func templateStrings(v any) ([]string, error) {
	switch v := v.(type) {
	case string:
		return []string{v}, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("expected a string, got %T", e)
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, fmt.Errorf("expected a string or a list, got %T", v)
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
		tag := st.Tag(i)
		value, ok := structTagValue(tag, "gog")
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

// structTagValue returns the value of key:"..." in a raw struct tag. Unlike
// reflect.StructTag it accepts newlines inside the value: gog input templates
// are multi-line and old gogen-gog read them with its own tag parser.
func structTagValue(tag, key string) (string, bool) {
	marker := key + `:"`
	i := strings.Index(tag, marker)
	if i < 0 {
		return "", false
	}
	s := tag[i+len(marker):]
	escaped := false
	for j := 0; j < len(s); j++ {
		switch {
		case escaped:
			escaped = false
		case s[j] == '\\':
			escaped = true
		case s[j] == '"':
			return s[:j], true
		}
	}
	return "", false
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

// renderTemplate substitutes ${name} with the DSL value. The whole template
// fails if a placeholder has no value, so a list of templates works as a list
// of alternatives.
func renderTemplate(tmpl string, props map[string]any) (string, bool) {
	return renderTemplateFunc(tmpl, props, func(s string) string { return s }, func(s string) string { return s })
}

// renderTemplateFunc is renderTemplate that passes the text of the template
// and the values through text and value. It calls them only for a template
// whose placeholders all have a value.
func renderTemplateFunc(tmpl string, props map[string]any, text, value func(string) string) (string, bool) {
	places := templatePlaceholder.FindAllStringSubmatchIndex(tmpl, -1)
	for _, m := range places {
		if _, ok := props[tmpl[m[2]:m[3]]]; !ok {
			return "", false
		}
	}
	var b strings.Builder
	end := 0
	for _, m := range places {
		b.WriteString(text(tmpl[end:m[0]]))
		b.WriteString(value(renderValue(props[tmpl[m[2]:m[3]]])))
		end = m[1]
	}
	b.WriteString(text(tmpl[end:]))
	return b.String(), true
}

// renderValue turns a DSL value into Go source. Arrays become composite
// literals with commas ({a, b}); fmt.Sprint's [a b] is not Go.
func renderValue(v any) string {
	switch v := v.(type) {
	case []any:
		parts := make([]string, 0, len(v))
		for _, e := range v {
			parts = append(parts, renderValue(e))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// inputType is one resolved item type with its template.
type inputType struct {
	named *types.Named
	pkg   *types.Package
	tmpl  *inputTemplate
}

// resolveInputType finds the type named by a DSL item (KeyInputEntity, ...)
// in the entity's package or its imports. Imported types are the normal case:
// the engine's input package is one of the entity package's imports.
func resolveInputType(pkg *types.Package, name string) (*types.Named, *types.Package, bool) {
	if obj := pkg.Scope().Lookup(name); obj != nil {
		if tn, ok := obj.(*types.TypeName); ok && !tn.IsAlias() {
			if named, ok := tn.Type().(*types.Named); ok {
				return named, pkg, true
			}
		}
	}
	var found *types.Named
	var foundPkg *types.Package
	for _, imp := range pkg.Imports() {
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
		return nil, nil, false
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

func joinQual(q, name string) string {
	if q == "" {
		return name
	}
	return q + "." + name
}

func (g *inputGen) qInput() string        { return g.p.qualify(g.inputPkg) }
func (g *inputGen) qn(name string) string { return joinQual(g.qInput(), name) }
func (g *inputGen) qEcs() string          { return g.p.qualify(g.ecsPkg) }
func (g *inputGen) qRect2() string        { return g.p.qualify(g.rect2Pkg) }

// typeRef names an item type: of the input package, or of the entity's own.
func (g *inputGen) typeRef(kind string) string {
	return joinQual(g.p.qualify(g.types[kind].pkg), kind)
}

// inputLocals are the names generated input code declares, which the
// expressions of a tag may use: s is the screen, i its input component. An
// import of the same name (import s "strings") is not meant there.
var inputLocals = []string{"s", "i", "o", "i_func", "inEntity", "used"}

// expr qualifies the packages in an expression of the tag of item's method.
func (g *inputGen) expr(item *inputItem, s string) string {
	s, err := g.p.resolveMarks(markNames(s, item.pos, inputLocals...))
	if err != nil && g.err == nil {
		g.err = fmt.Errorf("%s.%s: %v", g.e.name, item.Fn, err)
	}
	return s
}

// template qualifies the packages in the text of a template of item's type.
// One of another package has no files here: a name there is input, rl, or a
// package that the type's package or the input package imports.
func (g *inputGen) template(item *inputItem, s string) string {
	t := g.types[item.Kind]
	if t.pkg == g.p.pkg {
		if t.pkg != g.inputPkg {
			own, err := g.p.resolveMarks(markNames(s, t.tmpl.pos, inputLocals...))
			if err != nil && g.err == nil {
				g.err = fmt.Errorf("%s: %v", item.Kind, err)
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
		case g.p.pkg:
			return ""
		}
		return sdk.Outer(g.p.qualify(pkg))
	})
}

// render renders the first of the templates that item has the values for.
func (g *inputGen) render(templates []string, item *inputItem) (string, bool) {
	for _, tmpl := range templates {
		out, ok := renderTemplateFunc(tmpl, item.Props,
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
		return fmt.Errorf("%s: gog input requires an input component with SelectInputScheme/EnableInputScheme", e.name)
	}
	g := &inputGen{p: p, e: e, field: field, types: map[string]*inputType{}, samePackage: samePackage}
	for _, scheme := range spec.Schemes {
		for i := range scheme.Items {
			item := &scheme.Items[i]
			if strings.HasPrefix(item.Kind, "_") {
				continue
			}
			if _, ok := g.types[item.Kind]; ok {
				continue
			}
			named, pkg, found := resolveInputType(e.pkg, item.Kind)
			if !found {
				// gogen-gog skipped unknown types; the typo in the DSL was a
				// way to leave a trigger documented but disabled.
				continue
			}
			tmpl, err := readInputTemplate(named)
			if err != nil {
				return fmt.Errorf("%s.%s: %v", e.name, item.Fn, err)
			}
			if tmpl == nil {
				continue
			}
			g.types[item.Kind] = &inputType{named: named, pkg: pkg, tmpl: tmpl}
		}
	}
	g.inputPkg = g.findInputPkg(field)
	if g.inputPkg == nil {
		return fmt.Errorf("%s: cannot find the input package (item type or input component)", e.name)
	}
	g.ecsPkg = findEcs(e.pkg)
	if g.ecsPkg == nil {
		return fmt.Errorf("%s: cannot find the ecs package", e.name)
	}
	g.rect2Pkg = findImportByName(g.inputPkg, "rect2")
	if g.rect2Pkg == nil {
		return fmt.Errorf("%s: the input package does not import rect2", e.name)
	}
	g.rlPkg = findRaylib(g.inputPkg, e.pkg)
	if g.rlPkg == nil {
		return fmt.Errorf("%s: cannot find the raylib package for Keys", e.name)
	}

	// CreateInputScheme, Select/Enable/Disable.
	names := make([]string, 0, len(spec.Schemes))
	for name := range spec.Schemes {
		names = append(names, name)
	}
	sort.Strings(names)
	// A method the user declared is not generated; it may use the scheme
	// types (R107).
	if !hasOwnMethod(e.typ, "CreateInputScheme") {
		fmt.Fprintf(b, "\nfunc (s %s) CreateInputScheme(name string) %s {\n\tswitch name {\n", e.name, g.qn("InputScheme"))
		for _, name := range names {
			if name == "default" {
				continue
			}
			fmt.Fprintf(b, "\tcase %q:\n\t\treturn &%s{\n\t\t\tBaseInputScheme: %s(name, %s.MakeRef[%s](s.Id)),\n\t\t}\n",
				name, inputSchemeType(e, name), g.qn("MakeBaseInputScheme"), g.qEcs(), e.name)
		}
		fmt.Fprintf(b, "\t}\n\treturn &%s{\n\t\tBaseInputScheme: %s(name, %s.MakeRef[%s](s.Id)),\n\t}\n}\n",
			inputSchemeType(e, "default"), g.qn("MakeBaseInputScheme"), g.qEcs(), e.name)
	}

	extra, err := g.additionalInput()
	if err != nil {
		return err
	}
	for _, method := range inputMethods {
		if hasOwnMethod(e.typ, method) {
			continue
		}
		param, arg := "", ""
		if method == "SelectInputScheme" {
			param, arg = "name string", "s.CreateInputScheme(name)"
		}
		fmt.Fprintf(b, "\nfunc (s %s) %s(%s) {\n\ts.%s.%s(%s)\n", e.name, method, param, field, method, arg)
		writeInputCascade(g, b, e, method)
		extra.write(b, method)
		b.WriteString("}\n")
	}

	for _, name := range names {
		if err := generateInputScheme(g, b, spec.Schemes[name]); err != nil {
			return err
		}
	}
	return g.err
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

// inputFieldSpec is one generated trigger field of a scheme.
type inputFieldSpec struct {
	Name string
	Kind string
	Type *inputType
	Item *inputItem
}

// schemeFields deduplicates trigger names into struct fields, keeping the
// first kind (gogen-gog kept one field per name).
func (g *inputGen) schemeFields(scheme *inputScheme) ([]*inputFieldSpec, error) {
	var out []*inputFieldSpec
	byName := map[string]*inputFieldSpec{}
	for i := range scheme.Items {
		item := &scheme.Items[i]
		t := g.types[item.Kind]
		if t == nil {
			continue
		}
		if prev, ok := byName[item.Name]; ok {
			if prev.Kind != item.Kind {
				return nil, fmt.Errorf("%s: trigger %q has types %s and %s", g.e.name, item.Name, prev.Kind, item.Kind)
			}
			continue
		}
		fs := &inputFieldSpec{Name: item.Name, Kind: item.Kind, Type: t, Item: item}
		byName[item.Name] = fs
		out = append(out, fs)
	}
	return out, nil
}

func generateInputScheme(g *inputGen, b *strings.Builder, scheme *inputScheme) error {
	if scheme == nil {
		scheme = &inputScheme{Name: "default"}
	}
	fields, err := g.schemeFields(scheme)
	if err != nil {
		return err
	}
	name := inputSchemeType(g.e, scheme.Name)
	ecsQ := g.qEcs()
	fmt.Fprintf(b, "\ntype %s struct {\n\t%s[%s]\n", name, g.qn("BaseInputScheme"), g.e.name)
	for _, f := range fields {
		fmt.Fprintf(b, "\t%s %s.Ref[%s]\n", g.triggerField(f.Name), ecsQ, g.typeRef(f.Kind))
	}
	b.WriteString("}\n")

	fmt.Fprintf(b, "\nvar _ %s = (*%s)(nil)\n", g.qn("InputScheme"), name)
	fmt.Fprintf(b, "\nfunc (o *%s) Init() {}\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Prepare() { o.Rebuild() }\n", name)
	writeInputKeys(g, b, name, fields)
	writeInputLayout(g, b, name, fields)
	writeInputDefer(g, b, name, fields)
	fmt.Fprintf(b, "\nfunc (o *%s) Rebuild() { o.Build() }\n", name)
	writeInputBuild(g, b, name, scheme, fields)
	return nil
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

func writeInputKeys(g *inputGen, b *strings.Builder, name string, fields []*inputFieldSpec) {
	rlQ := g.p.qualify(g.rlPkg)
	fmt.Fprintf(b, "\nfunc (o *%s) Keys() map[%s.UnifiedKeyType]struct{} {\n\tkeys := map[%s.UnifiedKeyType]struct{}{}\n", name, rlQ, rlQ)
	for _, f := range fields {
		group, _ := keyGroup(f.Type.tmpl)
		if group == "" {
			continue
		}
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\tfor _, k := range o.%s.Get().%s.Key {\n\t\t\tkeys[k] = struct{}{}\n\t\t}\n\t}\n",
			g.triggerField(f.Name), g.triggerField(f.Name), group)
	}
	b.WriteString("\treturn keys\n}\n")
}

func writeInputLayout(g *inputGen, b *strings.Builder, name string, fields []*inputFieldSpec) {
	rectQ := g.qRect2()
	fmt.Fprintf(b, "\nfunc (o *%s) Layout(rect %s.Float32) {\n\ts := o.Screen()\n\ti := s.%s\n\t_ = i\n\t_ = s\n", name, rectQ, g.field)
	for _, f := range fields {
		bound, ok := f.Item.Props["bound"].(string)
		if !ok {
			continue
		}
		for _, group := range f.Type.tmpl.Groups {
			if group.Layout == "" {
				continue
			}
			fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\to.%s.Get().%s.%s(%s)\n\t}\n",
				g.triggerField(f.Name), g.triggerField(f.Name), group.Field, group.Layout, g.expr(f.Item, bound))
		}
	}
	b.WriteString("}\n")
}

func writeInputDefer(g *inputGen, b *strings.Builder, name string, fields []*inputFieldSpec) {
	fmt.Fprintf(b, "\nfunc (o *%s) Defer() {\n", name)
	for _, f := range fields {
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\to.%s = o.%s.Defer()\n\t}\n",
			g.triggerField(f.Name), g.triggerField(f.Name), g.triggerField(f.Name))
	}
	b.WriteString("}\n")
}

func writeInputBuild(g *inputGen, b *strings.Builder, name string, scheme *inputScheme, fields []*inputFieldSpec) {
	ecsQ := g.qEcs()
	fmt.Fprintf(b, "\nfunc (o *%s) Build() {\n\ts := o.Screen()\n\t_ = s\n", name)
	if len(fields) > 0 {
		fmt.Fprintf(b, "\tused := map[%s.Id]struct{}{}\n\t_ = used\n", ecsQ)
	}
	// Every item, including the repeated names of .enabled branches.
	for i := range scheme.Items {
		item := &scheme.Items[i]
		t := g.types[item.Kind]
		if t == nil {
			continue
		}
		if item.Condition != "" {
			fmt.Fprintf(b, "\tif %s {\n", g.expr(item, item.Condition))
			writeInputItem(g, b, "\t\t", item, t)
			b.WriteString("\t}\n")
		} else {
			b.WriteString("\t{\n")
			writeInputItem(g, b, "\t\t", item, t)
			b.WriteString("\t}\n")
		}
	}
	// Triggers whose condition turned false (or that are gone) are deferred.
	for _, f := range fields {
		field := g.triggerField(f.Name)
		fmt.Fprintf(b, "\tif o.%s.IsValid() {\n\t\tif _, ok := used[o.%s.Id]; !ok {\n\t\t\to.%s = o.%s.Defer()\n\t\t}\n\t}\n",
			field, field, field, field)
	}
	b.WriteString("}\n")
}

func writeInputItem(g *inputGen, b *strings.Builder, indent string, item *inputItem, t *inputType) {
	ecsQ := g.qEcs()
	field := g.triggerField(item.Name)
	typeRef := g.typeRef(item.Kind)
	typeQ := g.p.qualify(t.pkg)
	world := g.qn("World") + "()"
	alloc := fmt.Sprintf("%s.New%s(%s.%sStorageInOrCreate(%s))", typeQ, item.Kind, typeQ, item.Kind, world)
	if typeQ == "" {
		alloc = fmt.Sprintf("New%s(%sStorageInOrCreate(%s))", item.Kind, item.Kind, world)
	}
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
	field, ok := structField(g.types[item.Kind].named, group.Field)
	if !ok {
		return
	}
	ptr, ok := field.typ.Underlying().(*types.Pointer)
	if !ok {
		return
	}
	fmt.Fprintf(b, "%s{\n%si := inEntity.%s\n", indent, indent, group.Field)
	// What another branch of the trigger set is gone (R108).
	fmt.Fprintf(b, "%s*i = %s{}\n", indent, g.p.typeString(ptr.Elem()))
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
		if strings.Contains(st.Tag(i), `ecs:"self"`) {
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
			return &field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), embedded: f.Embedded()}, true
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
	// The children are fields of the entity's components; only one level is
	// generated here, the child's own Select/Enable/Disable continue.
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
			sf := st.Field(i)
			target, ref := refTarget(sf.Type())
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
			if ref {
				fmt.Fprintf(b, "\tif c := s.%s.%s; c.IsValid() {\n\t\tc.Get().%s%s\n\t}\n", f.name, sf.Name(), method, arg)
			} else {
				fmt.Fprintf(b, "\tif c := s.%s.%s; c != nil {\n\t\tc.%s%s\n\t}\n", f.name, sf.Name(), method, arg)
			}
		}
	}
}

// additionalInputHook is the method an entity declares to add input children
// the cascade cannot find: gogen-gog's AdditionalInputEntites.
const additionalInputHook = "AdditionalInputEntites"

// additionalInput is an entity's AdditionalInputEntites hook: the generated
// Select/Enable/DisableInputScheme pass the same call to each value it yields.
type additionalInput struct {
	ref     bool            // the hook yields ecs.Ref[T]: skip invalid refs, call T
	methods map[string]bool // the input methods the yielded value has
}

// additionalInput reads the entity's AdditionalInputEntites hook, if any.
//
// gogen-gog's hook yielded ecs.Id and looked each id up through
// ecs.Interface. GONE has no lookup from a raw id to an entity (D29), so the
// hook yields ecs.Ref[T] of an entity with an input scheme, or any value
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
		return fmt.Errorf("%s.%s: %s", g.e.name, additionalInputHook, fmt.Sprintf(format, args...))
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
		return nil, bad("yields ecs.Id: GONE has no lookup from an id to an entity (D29); yield ecs.Ref[T] or a value with the input scheme methods")
	}
	h := &additionalInput{methods: map[string]bool{}}
	if target, ref := refTarget(elem); target != nil && ref {
		if !g.hasInput(target) {
			return nil, bad("yields ecs.Ref[%s], which has no input scheme", target.Obj().Name())
		}
		h.ref = true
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
func (h *additionalInput) write(b *strings.Builder, method string) {
	if h == nil || !h.methods[method] {
		return
	}
	arg := "()"
	if method == "SelectInputScheme" {
		arg = "(name)"
	}
	fmt.Fprintf(b, "\tfor c := range s.%s() {\n", additionalInputHook)
	if h.ref {
		fmt.Fprintf(b, "\t\tif c.IsValid() {\n\t\t\tc.Get().%s%s\n\t\t}\n", method, arg)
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
var schemeMethods = []string{"Init", "Prepare", "Keys", "Layout", "Defer", "Rebuild", "Build"}

// triggerField returns the field of a scheme that holds the trigger name:
// the exported name, with "_" after it if the scheme has another meaning for
// it: its embedded base, a method of its own or one that InputScheme needs
// (trigger build is the field Build_, R102).
func (g *inputGen) triggerField(name string) string {
	name = exportName(name)
	taken := name == "BaseInputScheme" || name == "Screen" || slices.Contains(schemeMethods, name)
	if tn, ok := g.inputPkg.Scope().Lookup("InputScheme").(*types.TypeName); ok && !taken {
		if _, ok := tn.Type().Underlying().(*types.Interface); ok {
			taken = hasMethod(tn.Type(), name)
		}
	}
	if taken {
		name += "_"
	}
	return name
}

func exportName(s string) string {
	if s == "" {
		return "Item"
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}
