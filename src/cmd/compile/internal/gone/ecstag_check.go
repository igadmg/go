// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/syntax"
)

// tagPlace is a place an ecs tag stands at, with the keys that something reads
// there (D132, D133). A key nobody reads used to be skipped, so a misspelled
// one, or one put on the wrong field, took the component out of the saves, or
// let a task write what it was to read, without a word. A new key must be added
// here.
type tagPlace struct {
	what string
	keys []string
	// reported are the keys that are wrong here too, but for which the ECS
	// generator has an error of its own that says more.
	reported []string
}

var (
	entityField = &tagPlace{
		what:     "a field of an entity",
		keys:     []string{"a_", "abstract", "ref", "reference", "save", "transient", "virtual"},
		reported: []string{"read"},
	}
	entityBase = &tagPlace{
		what: "the base of an entity",
		keys: []string{"transient"},
	}
	queryField = &tagPlace{
		what:     "a field of a query",
		keys:     []string{"a_", "absent", "optional", "read", "ref"},
		reported: []string{"abstract", "virtual"},
	}
	componentField = &tagPlace{
		what: "a field of a component",
		keys: []string{"a", "dto", "ref", "reference", "self", "transient"},
	}
	worldField = &tagPlace{what: "an entity in a world"}

	entityMeta = &tagPlace{
		what: "the ecs.MetaTag of an entity",
		keys: []string{"archetype", "rare", "transient"},
	}
	queryMeta = &tagPlace{
		what: "the ecs.MetaTag of a query",
		keys: []string{"query"},
	}
	// Nothing reads the kinds system and task; programs that came from gogen
	// have them.
	structMeta = &tagPlace{
		what: "the ecs.MetaTag of a struct",
		keys: []string{"component", "event", "system", "task", "transient"},
	}

	tagPlaces = []*tagPlace{
		entityField, entityBase, queryField, componentField, worldField,
		entityMeta, queryMeta, structMeta,
	}
)

// tagPlaceOf returns the place of the tag of f, a field of a struct that file
// declares as kind.
func tagPlaceOf(file *syntax.File, kind syntax.GoneKind, f *syntax.Field) *tagPlace {
	embedded := f != nil && f.Name == nil
	marker := embedded && RuntimeMarker(file, f.Type) != ""
	switch kind {
	case syntax.GoneEntity:
		switch {
		case marker:
			return entityMeta
		case embedded:
			return entityBase
		}
		return entityField
	case syntax.GoneQuery:
		if marker {
			return queryMeta
		}
		return queryField
	case syntax.GoneWorld:
		return worldField
	}
	if marker {
		return structMeta
	}
	return componentField
}

// CheckECSTags reports what nobody reads in the ecs tags of every struct in
// the .gone files of files. It runs before lowering, which makes structs of the
// GONE declarations. A .go file is plain Go, and its tags are the user's (D50),
// except in the components that the ECS generator finds there
// (CheckComponentTags).
func CheckECSTags(files []*syntax.File, sink Sink) {
	for _, f := range files {
		if !IsGoneSource(f) {
			continue
		}
		kinds := make(map[*syntax.StructType]syntax.GoneKind)
		syntax.Inspect(f, func(n syntax.Node) bool {
			switch n := n.(type) {
			case *syntax.TypeDecl:
				if st, ok := n.Type.(*syntax.StructType); ok {
					kinds[st] = n.Gone
				}
			case *syntax.StructType:
				if kinds[n] != syntax.GoneBits { // the tags are the widths
					checkStructTags(f, kinds[n], n, sink)
				}
			}
			return true
		})
	}
}

// CheckComponentTags is CheckECSTags for the fields of one component, a struct
// of file. It does not look into structs inside it.
func CheckComponentTags(file *syntax.File, st *syntax.StructType, sink Sink) {
	checkStructTags(file, syntax.GoneNone, st, sink)
}

func checkStructTags(file *syntax.File, kind syntax.GoneKind, st *syntax.StructType, sink Sink) {
	for i, lit := range st.TagList {
		if lit == nil || lit.Kind != syntax.StringLit || i >= len(st.FieldList) || i > 0 && lit == st.TagList[i-1] {
			continue // X, Y int `ecs:"a"` is two fields with one tag
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			continue
		}
		if problem := brokenECSTag(text); problem != "" {
			goneErrorf(sink, lit.Pos(), "ecs: %s (D133)", problem)
			continue
		}
		place := tagPlaceOf(file, kind, st.FieldList[i])
		tag := ParseECSTag(text)
		keys, problem := tag.keys()
		if problem != "" {
			goneErrorf(sink, lit.Pos(), "ecs: %s in ecs:%q (D133)", problem, tag.Raw)
			continue
		}
		for _, key := range keys {
			if problem := place.check(key, tag.Raw); problem != "" {
				goneErrorf(sink, lit.Pos(), "ecs: %s", problem)
			}
		}
	}
}

// check returns what is wrong with key of the ecs tag raw at p, or "". A key
// with "_" after it is switched off, dto_ like a_, and does nothing anywhere.
func (p *tagPlace) check(key, raw string) string {
	if slices.Contains(p.keys, key) || slices.Contains(p.reported, key) {
		return ""
	}
	on, off := strings.CutSuffix(key, "_")
	var places []string
	for _, q := range tagPlaces {
		if slices.Contains(q.keys, on) {
			places = append(places, q.what)
		}
	}
	takes := p.what + " takes no keys"
	if len(p.keys) > 0 {
		takes = p.what + " takes " + strings.Join(p.keys, ", ")
	}
	switch {
	case len(places) == 0:
		return fmt.Sprintf("unknown key %q in ecs:%q; %s (D132)", key, raw, takes)
	case off:
		return ""
	}
	return fmt.Sprintf("key %q in ecs:%q belongs on %s; %s (D133)", key, raw, strings.Join(places, " or "), takes)
}

// keys returns the keys of t. The kind of a type may have the options in a flow
// map, `component: { transient }`, and they are keys too; what other keys have
// in theirs is not looked at. problem is set if an option has words that
// ParseECSTag drops: `dto save` is dto to it.
func (t ECSTag) keys() (keys []string, problem string) {
	add := func(option string) {
		key, value, _ := strings.Cut(option, ":")
		for _, s := range []string{key, value} {
			if len(strings.Fields(s)) > 1 && problem == "" {
				problem = fmt.Sprintf("no comma in %q", strings.TrimSpace(s))
			}
		}
		if key = strings.TrimSpace(key); key != "" {
			keys = append(keys, key)
		}
	}
	for rest := t.Raw; rest != ""; {
		i := strings.IndexAny(rest, ",{")
		if i < 0 {
			add(rest)
			break
		}
		option := rest[:i]
		if rest[i] == ',' {
			rest = rest[i+1:]
			add(option)
			continue
		}
		var flow string
		flow, rest, _ = strings.Cut(rest[i+1:], "}")
		add(option)
		if key, _, _ := strings.Cut(option, ":"); slices.Contains(structMeta.keys, strings.TrimSpace(key)) || slices.Contains(entityMeta.keys, strings.TrimSpace(key)) {
			for o := range strings.SplitSeq(flow, ",") {
				add(o)
			}
		}
	}
	return keys, problem
}

// brokenECSTag returns why reflect.StructTag.Get, and so ParseECSTag, does not
// see an ecs key that is in the struct tag, or "". It reads the tag as reflect
// does, key:"value" pairs with blanks between them.
func brokenECSTag(tag string) string {
	const want = `write ecs:"key, key", with no blanks around the colon`
	seen := false
	for {
		tag = strings.TrimLeft(tag, " ")
		i := 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		key := tag[:i]
		end := i + 2
		for end < len(tag) && tag[end] != '"' {
			if tag[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(tag) {
			break
		}
		if key == "ecs" {
			if seen {
				return "a second ecs key in a struct tag is not read: join them, ecs:\"key, key\""
			}
			seen = true
			if _, err := strconv.Unquote(tag[i+1 : end+1]); err != nil {
				return "the value of the ecs key is not a Go string of one line: " + want
			}
		}
		tag = tag[end+1:]
	}
	if mentionsECSKey(tag) {
		return fmt.Sprintf("the struct tag is not a list of key:\"value\" pairs from %q on, and its ecs key is not read: %s", tag, want)
	}
	return ""
}

// mentionsECSKey reports the word ecs in s that looks like a key.
func mentionsECSKey(s string) bool {
	for {
		before, after, ok := strings.Cut(s, "ecs")
		if !ok {
			return false
		}
		last, _ := utf8.DecodeLastRuneInString(before)
		inWord := last == '_' || unicode.IsLetter(last) || unicode.IsDigit(last)
		if next := strings.TrimLeft(after, " \t\r\n"); !inWord && next != "" && strings.ContainsRune(`:="`, rune(next[0])) {
			return true
		}
		s = after
	}
}
