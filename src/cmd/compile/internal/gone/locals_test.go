// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"
	"testing"
)

// Every name a generated function declares gets the generator's prefix;
// package-level names, imports, fields, selectors and labels do not (D70).
func TestPrefixLocals(t *testing.T) {
	src := `package p

func (c *Box[T]) M(fn func(ecs.Id) ecs.Id, n int) (out []T, err error) {
	c := c
	x := T{}
	m := map[string]int{c: 1}
	s := S{c: n, field: x}
	for i, v := range c.items {
		i, w := i, v
		_ = w
	}
	switch y := any(x).(type) {
	case int:
		_ = y
	default:
		_ = y.F
	}
	var ok bool
	if v, ok := m["a"]; ok {
		_ = v
	}
	f := func(a int) int { return a + n }
	Outer:
	for {
		break Outer
	}
	_ = ecs.Ref[T]{Id: fn(c.Id)}
	_ = ok
	_ = f
	_ = s
	return pkgLevel(c), nil
}

func Plain() int { return 1 }
`
	decls, err := ParseGenerated(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range decls {
		PrefixLocals(d, LocalPrefix("ecs"))
	}
	var b strings.Builder
	if err := DumpGenerated(&b, decls); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	p := "_gone_ecs_"
	for _, want := range []string{
		"func (" + p + "c *Box[" + p + "T]) M(" + p + "fn func(ecs.Id) ecs.Id, " + p + "n int) (" + p + "out []" + p + "T, " + p + "err error)",
		p + "c := " + p + "c",
		p + "x := " + p + "T{}",
		p + "m := map[string]int{ " + p + "c: 1, }",
		p + "s := S{ c: " + p + "n, field: " + p + "x, }",
		"for " + p + "i, " + p + "v := range " + p + "c.items",
		p + "i, " + p + "w := " + p + "i, " + p + "v",
		"switch " + p + "y := any(" + p + "x).(type)",
		"_ = " + p + "y.F",
		"var " + p + "ok bool",
		"if " + p + "v, " + p + "ok := " + p + "m[\"a\"]; " + p + "ok",
		p + "f := func(" + p + "a int) int { return " + p + "a + " + p + "n }",
		"Outer:",
		"break Outer",
		"ecs.Ref[" + p + "T]{ Id: " + p + "fn(" + p + "c.Id), }",
		"return pkgLevel(" + p + "c), nil",
		"func Plain() int { return 1 }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, p+p) {
		t.Errorf("a name was prefixed twice:\n%s", out)
	}
}
