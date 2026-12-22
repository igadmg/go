// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"

	"gone.ext/internal/codegen"
)

// The gog struct tag is a YAML-like flow mapping without the outer braces,
// as in gogen-gog:
//
//	gog:"new"
//	gog:"new: drawCall"
//	gog:"new: '#LayerGoods, @.Draw', prepare: { Layer: 'Named(LayerUI)' }"
//	gog:"new: { panel: '@.Draw' }"
//
// Order matters (positional `new` values, bare keys of a `new` map), so the
// parser keeps entries in source order. The gog:"input" tags of input.go are
// in the same syntax.

// tagKind is the kind of one tag node.
type tagKind int

const (
	tagBare   tagKind = iota // a key without a value: `new`, `{ a, b: c }`'s a
	tagScalar                // a string, quoted or not
	tagList                  // [a, b]
	tagMap                   // { k: v, ... }
)

// tagNode is one value of a gog tag.
type tagNode struct {
	kind tagKind
	str  string     // tagScalar
	list []*tagNode // tagList
	keys []string   // tagMap, in source order
	vals []*tagNode // tagMap, parallel to keys
}

// add appends an entry to a map node. A key has one value; the bare ones are
// a list.
func (n *tagNode) add(key string, v *tagNode) error {
	if old, ok := n.get(key); ok && v.kind != tagBare && old.kind != tagBare {
		return fmt.Errorf("%s: duplicate key", key)
	}
	n.keys = append(n.keys, key)
	n.vals = append(n.vals, v)
	return nil
}

// get returns the value of key in a map node.
func (n *tagNode) get(key string) (*tagNode, bool) {
	if n == nil || n.kind != tagMap {
		return nil, false
	}
	for i, k := range n.keys {
		if k == key {
			return n.vals[i], true
		}
	}
	return nil, false
}

// sorted returns the keys of a map node in alphabetical order.
func (n *tagNode) sorted() []string {
	return slices.Sorted(slices.Values(n.keys))
}

// at returns the value of key in a map node that has it.
func (n *tagNode) at(key string) *tagNode {
	v, _ := n.get(key)
	return v
}

// parseGogTag parses the gog key of a struct tag. It reports whether the tag
// has one.
func parseGogTag(structTag string) (*tagNode, bool, error) {
	value, ok, err := codegen.LookupTag(structTag, "gog")
	if err != nil || !ok {
		return nil, false, err
	}
	n, err := parseTagBody(value)
	if err != nil {
		return nil, true, fmt.Errorf("gog tag %q: %v", value, err)
	}
	return n, true, nil
}

// parseTagBody parses `k: v, k2, ...` as a map node.
func parseTagBody(s string) (*tagNode, error) {
	p := &tagParser{s: s}
	return p.end(p.mapBody(0))
}

// parseFlow parses one value: `{ k: v }`, `[a, b]` or a scalar. Every key has
// a value, which may start on the next line.
func parseFlow(s string) (*tagNode, error) {
	p := &tagParser{s: s, values: true}
	return p.end(p.value())
}

type tagParser struct {
	s      string
	i      int
	values bool // a key without a value is an error
}

// end returns n if nothing but white space follows it.
func (p *tagParser) end(n *tagNode, err error) (*tagNode, error) {
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.s) {
		return nil, fmt.Errorf("unexpected %q", p.s[p.i:])
	}
	return n, nil
}

// space skips white space and entry separators.
func (p *tagParser) space() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r', ',':
			p.i++
		default:
			return
		}
	}
}

// mapBody parses entries up to end (0 for the end of input, or '}').
func (p *tagParser) mapBody(end byte) (*tagNode, error) {
	n := &tagNode{kind: tagMap}
	for {
		p.space()
		if p.i >= len(p.s) {
			if end != 0 {
				return nil, fmt.Errorf("unterminated {")
			}
			return n, nil
		}
		if end != 0 && p.s[p.i] == end {
			p.i++
			return n, nil
		}
		key, err := p.key()
		if err != nil {
			return nil, err
		}
		p.skipBlank()
		if p.i < len(p.s) && p.s[p.i] == ':' {
			p.i++
			v, err := p.value()
			if err != nil {
				return nil, fmt.Errorf("%s: %v", key, err)
			}
			if err := n.add(key, v); err != nil {
				return nil, err
			}
			continue
		}
		if p.values {
			return nil, fmt.Errorf("%s: no value", key)
		}
		n.add(key, &tagNode{kind: tagBare})
	}
}

func (p *tagParser) skipBlank() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// skipToValue skips to a value that starts on a line below its key: a map, a
// list, a quoted string, or anything if keys have values.
func (p *tagParser) skipToValue() {
	i := p.i
	for i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[i]) >= 0 {
		i++
	}
	if i < len(p.s) && (p.values || strings.IndexByte("{['\"", p.s[i]) >= 0) {
		p.i = i
	}
}

// key reads a map key: quoted, or bare up to ':', ',' or a closing brace.
func (p *tagParser) key() (string, error) {
	if c := p.s[p.i]; c == '\'' || c == '"' {
		return p.quoted()
	}
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		if depth == 0 && (c == ':' || c == ',' || c == '}' || c == '\n') {
			break
		}
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		p.i++
	}
	key := strings.TrimSpace(p.s[start:p.i])
	if key == "" {
		return "", fmt.Errorf("empty key at %q", p.s[start:])
	}
	return key, nil
}

func (p *tagParser) value() (*tagNode, error) {
	p.skipToValue()
	p.skipBlank()
	if p.i >= len(p.s) {
		if p.values {
			return nil, fmt.Errorf("no value at the end")
		}
		return &tagNode{kind: tagBare}, nil
	}
	switch c := p.s[p.i]; c {
	case '{':
		p.i++
		return p.mapBody('}')
	case '[':
		p.i++
		return p.listBody()
	case '\'', '"':
		s, err := p.quoted()
		if err != nil {
			return nil, err
		}
		return &tagNode{kind: tagScalar, str: s}, nil
	case ',', '}', ']', '\n':
		if p.values {
			return nil, fmt.Errorf("no value at %q", p.s[p.i:])
		}
		return &tagNode{kind: tagBare}, nil
	}
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		if depth == 0 && (c == ',' || c == '}' || c == ']' || c == '\n') {
			break
		}
		if depth == 0 && c == ':' {
			return nil, fmt.Errorf("unexpected : in the value %q (quote it, or put a comma before the key)", p.s[start:p.i])
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		p.i++
	}
	return &tagNode{kind: tagScalar, str: strings.TrimSpace(p.s[start:p.i])}, nil
}

func (p *tagParser) listBody() (*tagNode, error) {
	n := &tagNode{kind: tagList}
	for {
		p.space()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("unterminated [")
		}
		if p.s[p.i] == ']' {
			p.i++
			return n, nil
		}
		start := p.i
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		if p.i == start {
			return nil, fmt.Errorf("unexpected %q in a list", p.s[p.i])
		}
		n.list = append(n.list, v)
	}
}

func (p *tagParser) quoted() (string, error) {
	q := p.s[p.i]
	p.i++
	start := p.i
	for p.i < len(p.s) && p.s[p.i] != q {
		p.i++
	}
	if p.i >= len(p.s) {
		return "", fmt.Errorf("unterminated %c", q)
	}
	s := p.s[start:p.i]
	p.i++
	return s, nil
}

// newSpec is the `new` part of a gog tag.
//
// The values bind the parameters of the target's Init, as gogen-gog does:
// positional values bind the parameters in order, keyed values (the map form)
// bind the parameter that sets the target's field of that name. A value is
// either an expression or a new name for the parameter; see isExprValue.
//
//	new                           -> every parameter keeps its name
//	new: drawCall                 -> rename the first parameter
//	new: '#LayerGoods, @.Draw'    -> Init(LayerGoods, e.Draw)
//	new: 'world, player'          -> rename two parameters
//	new: [world, player]          -> the same as a list
//	new: { panel: '@.Draw', x }   -> bind by target field; x is positional
type newSpec struct {
	present    bool
	positional []string
	keys       []string // keyed values, in source order
	keyed      map[string]string
}

// newSpecOf returns the new spec of the struct tag of the field at pos. The
// names in its expressions are marked with pos (markNames).
func newSpecOf(structTag string, pos token.Pos) (newSpec, error) {
	n, ok, err := parseGogTag(structTag)
	if err != nil || !ok {
		return newSpec{}, err
	}
	v, ok := n.get("new")
	if !ok {
		return newSpec{}, nil
	}
	spec, err := newSpecFromNode(v)
	for i, v := range spec.positional {
		if isExprValue(v) {
			spec.positional[i] = markNames(v, pos)
		}
	}
	for k, v := range spec.keyed {
		if isExprValue(v) {
			spec.keyed[k] = markNames(v, pos)
		}
	}
	return spec, err
}

func newSpecFromNode(v *tagNode) (newSpec, error) {
	spec := newSpec{present: true, keyed: map[string]string{}}
	switch v.kind {
	case tagBare:
	case tagScalar:
		spec.positional = splitValues(v.str)
	case tagList:
		for _, item := range v.list {
			if item.kind != tagScalar {
				return newSpec{}, fmt.Errorf("new: list items must be values")
			}
			spec.positional = append(spec.positional, strings.TrimSpace(item.str))
		}
	case tagMap:
		for i, k := range v.keys {
			switch val := v.vals[i]; val.kind {
			case tagBare:
				spec.positional = append(spec.positional, k)
			case tagScalar:
				spec.keys = append(spec.keys, k)
				spec.keyed[k] = strings.TrimSpace(val.str)
			default:
				return newSpec{}, fmt.Errorf("new: %s: value must be a string", k)
			}
		}
	}
	return spec, nil
}

// splitValues splits a `new` string on top-level commas: 'a, f(b, c)' is
// two values.
func splitValues(s string) []string {
	var out []string
	depth := 0
	start := 0
	add := func(v string) {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				add(s[start:i])
				start = i + 1
			}
		}
	}
	add(s[start:])
	return out
}

// isExprValue reports whether a `new` value is an expression rather than a
// parameter name. As in gogen-gog, the entity (@, @.Draw), anything with a dot
// (gfx.LayerAuto, colony.Get().PlayerRef()) and anything marked with # (a
// plain global or a literal: #LayerGoods, #0) is an expression. A value that
// is not an identifier cannot name a parameter, so it is an expression too.
func isExprValue(v string) bool {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "@") || strings.HasPrefix(v, "#") || strings.Contains(v, ".") {
		return true
	}
	return !isIdent(v)
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}

// prepareOverride is one entry of `prepare: { Field: 'Named(LayerUI)' }`.
type prepareOverride struct {
	field string
	expr  string // the end of a method name and its arguments, their names marked
}

// prepareOverrides returns the prepare part of the struct tag of the field at
// pos.
func prepareOverrides(structTag string, pos token.Pos) ([]prepareOverride, error) {
	n, ok, err := parseGogTag(structTag)
	if err != nil || !ok {
		return nil, err
	}
	v, ok := n.get("prepare")
	if !ok {
		return nil, nil
	}
	if v.kind != tagMap {
		return nil, fmt.Errorf("prepare must be a map: { Field: 'Named(args)' }")
	}
	var out []prepareOverride
	for i, k := range v.keys {
		if val := v.vals[i]; val.kind != tagScalar || val.str == "" {
			return nil, fmt.Errorf("prepare: %s: the value must be the end of a method name: %s: 'Named(args)'", k, k)
		}
		method, args, call := strings.Cut(v.vals[i].str, "(")
		if call {
			method += "(" + markNames(args, pos)
		}
		out = append(out, prepareOverride{k, method})
	}
	return out, nil
}

// checkGogTag reports what gog would not read in the gog tags of the fields of
// type t, an entity or a component. An unknown key without a value is left
// alone: in `new: citizen, profession`, profession is one. So is a key with a
// value that is switched off by a leading _ or no_.
func checkGogTag(t *types.Named, entity bool) error {
	st := t.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if err := checkFieldTag(t.Obj().Name(), st.Tag(i), f.Pos(), entity); err != nil {
			return codegen.Errorf(f.Pos(), "%s.%s: %v", t.Obj().Name(), f.Name(), err)
		}
	}
	return nil
}

func checkFieldTag(owner, tag string, pos token.Pos, entity bool) error {
	n, ok, err := parseGogTag(tag)
	if err != nil || !ok {
		return err
	}
	if _, err := newSpecOf(tag, pos); err != nil {
		return err
	}
	if _, err := prepareOverrides(tag, pos); entity && err != nil {
		return err
	}
	for i, k := range n.keys {
		switch {
		case k == "new" || k == "input" || k == "prepare" && entity:
		case n.vals[i].kind == tagBare || strings.HasPrefix(k, "_") || strings.HasPrefix(k, "no_"):
		case k == "prepare":
			return fmt.Errorf("gog prepare is for the fields of an entity: write %s.Prepare", owner)
		default:
			return fmt.Errorf("unknown key %q in the gog tag (it has new, prepare, input)", k)
		}
	}
	return nil
}
