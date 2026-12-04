// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// Every component and entity of the package gets an exported type id for
// task barriers (D54); RegisterWorld registers the component ids.
func TestExportedTypeIds(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Pos struct{ X int }
type Vel struct{ X int }
type Hp struct{ N int }

type Mover entity {
	Pos *Pos
	Vel *Vel
}

type HpQuery query {
	Hp *Hp
}

var _ = ecs.MetaTag{}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		`var Pos_Type = &ecs.TypeId{ Name: "demo.Pos",`,
		`var Vel_Type = &ecs.TypeId{ Name: "demo.Vel",`,
		`var Hp_Type = &ecs.TypeId{ Name: "demo.Hp",`,
		`var Mover_Type = &_MoverType`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s:\n%s", want, out)
		}
	}
	reg := out[strings.Index(out, "func RegisterWorld()"):]
	if !strings.Contains(reg, "ecs.RegisterComponents(EcsPackage, []*ecs.TypeId{Hp_Type, Pos_Type, Vel_Type})") {
		t.Errorf("RegisterWorld does not register the component ids:\n%s", reg)
	}
}

// A package of queries only still registers its components.
func TestComponentTypeIdsWithoutEntities(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Hp struct{ N int }

type HpQuery query {
	Hp *Hp
}

var _ = ecs.MetaTag{}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if !strings.Contains(out, "func RegisterWorld()") || !strings.Contains(out, "RegisterComponents(EcsPackage, []*ecs.TypeId{Hp_Type})") {
		t.Errorf("no registration of the component ids:\n%s", out)
	}
}
