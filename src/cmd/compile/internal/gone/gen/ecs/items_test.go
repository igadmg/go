// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// Every storage gets EcsItems: Enum for code that does not know the entity
// type, each live entity with its id. And EcsItem, the entity of one id.
func TestStorageEcsItems(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Pos struct{ X, Y int }

type Node entity {
	Pos *Pos
}

type Empty entity {
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, storage := range []string{"NodeStorage", "EmptyStorage"} {
		want := "func (s *" + storage + ") EcsItems() func(yield func(ecs.Id, any) bool) { " +
			"return func(yield func(ecs.Id, any) bool) { " +
			"for id := range s.EntityIds() { if !yield(id, s.entityAt(id)) { return } } } }"
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
		want = "func (s *" + storage + ") EcsItem(id ecs.Id) (any, bool) { return s.load(id) }"
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}
