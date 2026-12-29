// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"slices"
	"strings"

	"cmd/compile/internal/syntax"
)

// The keys of an ecs tag (D132). A key nobody reads used to be skipped, so a
// misspelled one took the component out of the saves, or let a task write what
// it was to read, without a word. A new key must be added here.
var (
	// ecsFieldKeys are the keys on a field of an entity, a query or a
	// component.
	ecsFieldKeys = []string{
		"a", "absent", "abstract", "dto", "optional", "read", "ref",
		"reference", "save", "self", "transient", "virtual",
	}

	// ecsTypeKeys are the keys on an embedded ecs.MetaTag (or ecs.Archetype,
	// ecs.Query): the kind of the type and the options of the whole type.
	// Nothing reads the kinds system and task; programs that came from gogen
	// have them.
	ecsTypeKeys = []string{
		"archetype", "component", "event", "query", "rare", "system", "task",
		"transient", "world",
	}
)

// CheckECSTags reports the unknown keys in the ecs tags of every struct in the
// .gone files of files. A .go file is plain Go, and its tags are the user's
// (D50), except in the components that the ECS generator finds there
// (CheckStructTags).
func CheckECSTags(files []*syntax.File, sink Sink) {
	for _, f := range files {
		if !IsGoneSource(f) {
			continue
		}
		syntax.Inspect(f, func(n syntax.Node) bool {
			if st, ok := n.(*syntax.StructType); ok {
				CheckStructTags(f, st, sink)
			}
			return true
		})
	}
}

// CheckStructTags reports the unknown keys in the ecs tags of the fields of
// st, a struct of file. It does not look into structs inside it.
func CheckStructTags(file *syntax.File, st *syntax.StructType, sink Sink) {
	for i, lit := range st.TagList {
		if lit == nil || i >= len(st.FieldList) || i > 0 && lit == st.TagList[i-1] {
			continue // X, Y int `ecs:"a"` is two fields with one tag
		}
		f, keys, what := st.FieldList[i], ecsFieldKeys, "a field"
		if f != nil && f.Name == nil {
			if marker := RuntimeMarker(file, f.Type); marker != "" {
				keys, what = ecsTypeKeys, "ecs."+marker
			}
		}
		tag := ParseECSTagLit(lit)
		for _, key := range tag.unknownKeys(keys) {
			goneErrorf(sink, lit.Pos(), "ecs: unknown key %q in ecs:%q; %s takes %s (D132)", key, tag.Raw, what, strings.Join(keys, ", "))
		}
	}
}

// unknownKeys returns the keys of t that are not in known. A key with "_"
// after it is switched off: dto_, a_. The kind of a type may have the options in
// a flow map, `component: { transient }`; what other keys have in theirs is not
// looked at.
func (t ECSTag) unknownKeys(known []string) []string {
	var unknown []string
	check := func(s string) {
		key, _, _ := strings.Cut(s, ":")
		key = strings.TrimSpace(key)
		if i := strings.IndexAny(key, " \t"); i >= 0 {
			key = key[:i] // as ParseECSTag cuts it
		}
		if key != "" && !slices.Contains(known, key) && !slices.Contains(known, strings.TrimSuffix(key, "_")) {
			unknown = append(unknown, key)
		}
	}
	for rest := t.Raw; rest != ""; {
		var option string
		if i := strings.IndexAny(rest, ",{"); i < 0 {
			option, rest = rest, ""
		} else if rest[i] == ',' {
			option, rest = rest[:i], rest[i+1:]
		} else {
			var flow string
			option = rest[:i]
			flow, rest, _ = strings.Cut(rest[i+1:], "}")
			if key, _, _ := strings.Cut(option, ":"); slices.Contains(ecsTypeKeys, strings.TrimSpace(key)) {
				for o := range strings.SplitSeq(flow, ",") {
					check(o)
				}
			}
		}
		check(option)
	}
	return unknown
}
