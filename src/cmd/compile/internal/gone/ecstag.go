// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"reflect"
	"strconv"
	"strings"

	"cmd/compile/internal/syntax"
)

// ECSTag is the value of the ecs key of a struct tag: a comma-separated
// list of options, each a name or "name: value" (`ecs:"a: Pos, save"`,
// `ecs:"rare: 4"`). The first option of an ecs.MetaTag's tag is the kind of
// the declaration (archetype, query, event, component). The whole lowering
// and every generator of the compiler read ecs tags through it, so they
// split and trim options alike.
//
// A value is not parsed further: a flow map (`component: {transient}`) is
// one option named component, and a comma inside it starts a new option.
type ECSTag struct {
	Raw     string // the value of the ecs key, as reflect.StructTag.Get gives it
	Options []ECSOption
}

// ECSOption is one option of an ECSTag.
type ECSOption struct {
	Name     string // trimmed, up to ':', '{' or a blank
	Value    string // trimmed text after ':'
	HasValue bool   // the option has a ':'
}

// ParseECSTag parses the ecs key of tag, an unquoted struct tag.
func ParseECSTag(tag string) ECSTag {
	raw := reflect.StructTag(tag).Get("ecs")
	t := ECSTag{Raw: raw}
	if strings.TrimSpace(raw) == "" {
		return t
	}
	for _, part := range strings.Split(raw, ",") {
		name, value, hasValue := strings.Cut(part, ":")
		name = strings.TrimSpace(name)
		if i := strings.IndexAny(name, "{ \t"); i >= 0 {
			name = name[:i]
		}
		t.Options = append(t.Options, ECSOption{Name: name, Value: strings.TrimSpace(value), HasValue: hasValue})
	}
	return t
}

// ParseECSTagLit parses the ecs key of a struct tag literal; a literal that
// does not unquote has no options.
func ParseECSTagLit(lit *syntax.BasicLit) ECSTag {
	if lit == nil {
		return ECSTag{}
	}
	tag, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ECSTag{}
	}
	return ParseECSTag(tag)
}

// withECSTag returns the struct tag lit with value as its ecs key, first: a
// tag may repeat a key, and the first one counts.
func withECSTag(lit *syntax.BasicLit, value string) string {
	out := "ecs:" + strconv.Quote(value)
	if lit == nil {
		return out
	}
	tag, err := strconv.Unquote(lit.Value)
	if err != nil {
		return out
	}
	for rest := strings.TrimSpace(tag); rest != ""; rest = strings.TrimSpace(rest) {
		key, after, ok := strings.Cut(rest, ":")
		quoted, err := strconv.QuotedPrefix(after)
		if !ok || err != nil {
			break // not a tag of keys: reflect reads no further either
		}
		if key != "ecs" {
			out += " " + key + ":" + quoted
		}
		rest = after[len(quoted):]
	}
	return out
}

// quoteTag writes a struct tag as people do, in backquotes if it can.
func quoteTag(tag string) string {
	if strconv.CanBackquote(tag) {
		return "`" + tag + "`"
	}
	return strconv.Quote(tag)
}

// Kind returns the name of the first option: the kind of an ecs.MetaTag.
func (t ECSTag) Kind() string {
	if len(t.Options) == 0 {
		return ""
	}
	return t.Options[0].Name
}

// Has reports an option named name.
func (t ECSTag) Has(name string) bool {
	_, ok := t.Lookup(name)
	return ok
}

// Lookup returns the first option named name.
func (t ECSTag) Lookup(name string) (ECSOption, bool) {
	for _, o := range t.Options {
		if o.Name == name {
			return o, true
		}
	}
	return ECSOption{}, false
}
