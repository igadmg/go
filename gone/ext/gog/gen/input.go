// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/types"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// inputSpec is the parsed `gog:"input: ..."` of one entity.
type inputSpec struct {
	Schemes   map[string]*inputScheme
	Condition string
}

type inputScheme struct {
	Name  string
	Items []inputItem
}

type inputItem struct {
	Name  string
	Kind  string
	Props map[string]string
	Fn    string
}

// collectInputs finds input doc tags on entity methods.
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
			for name := range spec.Schemes {
				for j := range spec.Schemes[name].Items {
					spec.Schemes[name].Items[j].Fn = fn.Name()
				}
			}
			if out[e] == nil {
				out[e] = &inputSpec{Schemes: map[string]*inputScheme{}}
			}
			if out[e].Condition == "" {
				out[e].Condition = spec.Condition
			}
			for name, scheme := range spec.Schemes {
				if out[e].Schemes[name] == nil {
					out[e].Schemes[name] = &inputScheme{Name: name}
				}
				out[e].Schemes[name].Items = append(out[e].Schemes[name].Items, scheme.Items...)
			}
		}
	}
	for _, spec := range out {
		for _, scheme := range spec.Schemes {
			seen := map[string]bool{}
			unique := scheme.Items[:0]
			for _, item := range scheme.Items {
				if seen[item.Name] {
					continue
				}
				seen[item.Name] = true
				unique = append(unique, item)
			}
			scheme.Items = unique
			sort.Slice(scheme.Items, func(i, j int) bool { return scheme.Items[i].Name < scheme.Items[j].Name })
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
	for itemName, schemes := range items {
		for schemeName, def := range schemes {
			def = resolveAlias(schemes, def, map[string]bool{})
			m, ok := def.(map[string]any)
			if !ok {
				continue
			}
			// A scheme with no items (`desktop: {}`) still exists: it gets a
			// type with no Item fields and an empty Build. It must not fall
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
			var kind string
			if len(kinds) > 0 {
				kind = kinds[0]
			}
			props := map[string]string{}
			if pm, ok := m[kind].(map[string]any); ok {
				for k, v := range pm {
					props[k] = fmt.Sprint(v)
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
	for _, s := range spec.Schemes {
		// The same trigger can be declared more than once (several key
		// alternatives). gogen kept one field per name; do the same instead
		// of emitting duplicate struct fields.
		seen := map[string]bool{}
		unique := s.Items[:0]
		for _, item := range s.Items {
			if seen[item.Name] {
				continue
			}
			seen[item.Name] = true
			unique = append(unique, item)
		}
		s.Items = unique
		sort.Slice(s.Items, func(i, j int) bool { return s.Items[i].Name < s.Items[j].Name })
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

// generateInput emits CreateInputScheme/Select/Enable/Disable and the per
// scheme types for one entity.
func generateInput(p *printer, b *strings.Builder, e *entity, spec *inputSpec) error {
	field, ok := inputField(e)
	if !ok {
		return fmt.Errorf("%s: gog input requires an input component with SelectInputScheme/EnableInputScheme", e.name)
	}
	p.qualify(types.NewPackage("gone.ext/gog/input", "goginput"))

	names := make([]string, 0, len(spec.Schemes))
	for name := range spec.Schemes {
		names = append(names, name)
	}
	sort.Strings(names)

	fmt.Fprintf(b, "\nfunc (s %s) CreateInputScheme(name string) goginput.Scheme {\n\tswitch name {\n", e.name)
	for _, name := range names {
		if name == "default" {
			continue
		}
		fmt.Fprintf(b, "\tcase %q:\n\t\treturn &%s{\n\t\t\tBase: goginput.MakeBase(name, s),\n\t\t}\n", name, inputSchemeType(e, name))
	}
	fmt.Fprintf(b, "\t}\n\treturn &%s{\n\t\tBase: goginput.MakeBase(name, s),\n\t}\n}\n", inputSchemeType(e, "default"))

	fmt.Fprintf(b, "\nfunc (s %s) SelectInputScheme(name string) {\n\ts.%s.SelectInputScheme(s.CreateInputScheme(name))\n}\n", e.name, field)
	fmt.Fprintf(b, "\nfunc (s %s) EnableInputScheme() {\n\ts.%s.EnableInputScheme()\n}\n", e.name, field)
	fmt.Fprintf(b, "\nfunc (s %s) DisableInputScheme() {\n\ts.%s.DisableInputScheme()\n}\n", e.name, field)

	for _, name := range names {
		if err := generateInputScheme(p, b, e, spec.Schemes[name], spec.Condition); err != nil {
			return err
		}
	}
	return nil
}

func inputField(e *entity) (string, bool) {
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

func inputSchemeType(e *entity, scheme string) string {
	return e.name + "InputScheme_" + exportName(scheme)
}

func generateInputScheme(p *printer, b *strings.Builder, e *entity, scheme *inputScheme, condition string) error {
	if scheme == nil {
		scheme = &inputScheme{Name: "default"}
	}
	name := inputSchemeType(e, scheme.Name)
	fmt.Fprintf(b, "\ntype %s struct {\n\tgoginput.Base[%s]\n", name, e.name)
	for _, item := range scheme.Items {
		fmt.Fprintf(b, "\t%s goginput.Item\n", exportName(item.Name))
	}
	b.WriteString("}\n")
	fmt.Fprintf(b, "\nvar _ goginput.Scheme = (*%s)(nil)\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Init() {}\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Prepare() { o.Rebuild() }\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Layout(area any) {}\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Defer() {}\n", name)
	fmt.Fprintf(b, "\nfunc (o *%s) Rebuild() { o.Build() }\n", name)
	// s is the screen: item callbacks and the condition use it. A scheme
	// with no items (main's `desktop: {}`) has nothing to bind.
	usesScreen := false
	for _, item := range scheme.Items {
		usesScreen = usesScreen || item.Fn != ""
	}
	fmt.Fprintf(b, "\nfunc (o *%s) Build() {\n", name)
	switch {
	case usesScreen:
		b.WriteString("\ts := o.Screen()\n")
	case condition != "":
		// The condition (.enabled) may or may not refer to s.
		b.WriteString("\ts := o.Screen()\n\t_ = s\n")
	}
	indent := "\t"
	if condition != "" {
		fmt.Fprintf(b, "\tif %s {\n", condition)
		indent = "\t\t"
	}
	for _, item := range scheme.Items {
		props := "nil"
		if len(item.Props) > 0 {
			keys := make([]string, 0, len(item.Props))
			for k := range item.Props {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var sb strings.Builder
			sb.WriteString("map[string]string{")
			for i, k := range keys {
				if i > 0 {
					sb.WriteString(", ")
				}
				fmt.Fprintf(&sb, "%q: %q", k, item.Props[k])
			}
			sb.WriteString("}")
			props = sb.String()
		}
		fn := "nil"
		if item.Fn != "" {
			fn = "s." + item.Fn
		}
		fmt.Fprintf(b, "%so.%s = goginput.MakeItem(%q, %q, %s, %s)\n",
			indent, exportName(item.Name), item.Name, item.Kind, props, fn)
	}
	if condition != "" {
		b.WriteString("\t}\n")
	}
	b.WriteString("}\n")
	return nil
}

func exportName(s string) string {
	if s == "" {
		return "Item"
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}
