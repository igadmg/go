// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// An import named like a local of generated code is not used by it: the
// package is imported once more under a free name (R10, D69).
func TestShadowedImportAlias(t *testing.T) {
	out, errs := generateFiles(t, nil, `package demo

import c "ecs"

type Data struct{ X int }

type Link struct {
	byRef map[c.Ref[Data]]int
	to    c.Ref[Data]
}

type Node entity {
	Link *Link
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"func (c *Link) EcsRemapIds(fn func(ecs.Id) ecs.Id)",
		"m0 := make(map[ecs.Ref[Data]]int, len(c.byRef))",
		"ecs.RemapKey(k0.Id, fn)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	// Descriptors keep the declared type text; code does not use c.
	for _, bad := range []string{"make(map[c.", "c.RemapKey", "func(c.Id)"} {
		if strings.Contains(out, bad) {
			t.Errorf("output uses the shadowed import c (%q):\n%s", bad, out)
		}
	}
}

// An entity or a type of world data named like a local of generated code
// is an error: generated code names it inside such a function (R10, D69).
func TestReservedNames(t *testing.T) {
	_, errs := generateFiles(t, nil, `package demo

import "ecs"

type loc struct{ X int }

type Pos struct {
	At loc
}

type e entity {
	Pos *Pos
}

type Unit entity {
	Pos *Pos
}

type W world {
	e
	Unit
}

var _ ecs.Id
`)
	want := []string{"entity e has the name of a local", "type loc of world data has the name of a local"}
	if len(errs) != len(want) {
		t.Fatalf("errors = %q, want %d", errs, len(want))
	}
	for _, w := range want {
		found := false
		for _, e := range errs {
			if strings.Contains(e, w) && strings.Contains(e, "(D69)") {
				found = true
			}
		}
		if !found {
			t.Errorf("no error %q in %q", w, errs)
		}
	}
}
