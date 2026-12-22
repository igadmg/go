// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/token"
	"strings"
	"unicode"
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
// parser keeps entries in source order.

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

// lookupStructTag returns the raw value of key in a Go struct tag. Unlike
// reflect.StructTag it accepts a value spanning several lines, which gog tags
// with maps do: `gog:"new: {\n\tpanel: '@.Draw',\n}"`.
func lookupStructTag(tag, key string) (string, bool) {
	for tag != "" {
		i := 0
		for i < len(tag) && (tag[i] == ' ' || tag[i] == '\t' || tag[i] == '\n' || tag[i] == '\r') {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]
		// Scan the quoted value; \" and \\ are escapes.
		i = 1
		var b strings.Builder
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' && i+1 < len(tag) {
				i++
			}
			b.WriteByte(tag[i])
			i++
		}
		if i >= len(tag) {
			break
		}
		tag = tag[i+1:]
		if name == key {
			return b.String(), true
		}
	}
	return "", false
}

// parseGogTag parses the gog key of a struct tag. A missing key returns
// (nil, false, nil).
func parseGogTag(structTag string) (*tagNode, bool, error) {
	value, ok := lookupStructTag(structTag, "gog")
	if !ok {
		return nil, false, nil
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
	n, err := p.mapBody(0)
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.s) {
		return nil, fmt.Errorf("unexpected %q", p.s[p.i:])
	}
	return n, nil
}

type tagParser struct {
	s string
	i int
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
			n.keys = append(n.keys, key)
			n.vals = append(n.vals, v)
			continue
		}
		n.keys = append(n.keys, key)
		n.vals = append(n.vals, &tagNode{kind: tagBare})
	}
}

func (p *tagParser) skipBlank() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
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
	p.skipBlank()
	if p.i >= len(p.s) {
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
	case ',', '}', '\n':
		return &tagNode{kind: tagBare}, nil
	}
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		if depth == 0 && (c == ',' || c == '}' || c == ']' || c == '\n') {
			break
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
		v, err := p.value()
		if err != nil {
			return nil, err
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

// prepareOverrides returns `prepare: { Field: 'Expr', ... }` of the struct
// tag of the field at pos. Expr is the end of a method name and its
// arguments, whose names are marked (markNames).
func prepareOverrides(structTag string, pos token.Pos) map[string]string {
	n, ok, err := parseGogTag(structTag)
	if err != nil || !ok {
		return nil
	}
	v, ok := n.get("prepare")
	if !ok || v.kind != tagMap {
		return nil
	}
	out := map[string]string{}
	for i, k := range v.keys {
		if val := v.vals[i]; val.kind == tagScalar && val.str != "" {
			method, args, _ := strings.Cut(val.str, "(")
			if out[k] = method; args != "" {
				out[k] += "(" + markNames(args, pos)
			}
		}
	}
	return out
}
