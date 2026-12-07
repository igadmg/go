// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk

import (
	"strings"
	"testing"
)

// The go/ast pass renames what the compiler's PrefixLocals renames (D70).
func TestPrefixFileLocals(t *testing.T) {
	src := `package p

import "ecs"

// M has a comment.
func (c *Box[T]) M(fn func(ecs.Id) ecs.Id, n int) (out []T) {
	c := c
	m := map[string]int{c.k: 1}
	s := S{c: n}
	for i, v := range c.items {
		i, w := i, v
		_ = w
	}
	switch y := any(s).(type) {
	case int:
		_ = y
	}
	f := func(a int) int { return a + n }
	_ = ecs.Ref[T]{Id: fn(c.Id)}
	_, _ = m, f
	return pkgLevel(c)
}
`
	out, err := PrefixFileLocals(src, LocalPrefix("gog"))
	if err != nil {
		t.Fatal(err)
	}
	p := "_gone_gog_"
	for _, want := range []string{
		"// M has a comment.",
		"func (" + p + "c *Box[" + p + "T]) M(" + p + "fn func(ecs.Id) ecs.Id, " + p + "n int) (" + p + "out []" + p + "T)",
		p + "c := " + p + "c",
		p + "m := map[string]int{" + p + "c.k: 1}",
		p + "s := S{c: " + p + "n}",
		"for " + p + "i, " + p + "v := range " + p + "c.items",
		p + "i, " + p + "w := " + p + "i, " + p + "v",
		"switch " + p + "y := any(" + p + "s).(type)",
		"_ = " + p + "y",
		p + "f := func(" + p + "a int) int { return " + p + "a + " + p + "n }",
		"ecs.Ref[" + p + "T]{Id: " + p + "fn(" + p + "c.Id)}",
		"return pkgLevel(" + p + "c)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, p+p) {
		t.Errorf("a name was prefixed twice:\n%s", out)
	}
}
