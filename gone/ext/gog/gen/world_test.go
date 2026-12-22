// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"strings"
	"testing"
)

// worldSrc declares Unit, whose Outer component nests an Inner that creates
// a Draw, and a world Game with the given storage fields.
func worldSrc(fields string) string {
	return `package p
import "ecs"
` + ecsEntity("Draw", "") + `
type Inner struct {
	Call ecs.Ref[Draw] ` + "`gog:\"new\"`" + `
	Peer ecs.Ref[Draw] ` + "`ecs:\"reference\"`" + `
	All  []ecs.Ref[Draw]
}
type Outer struct {
	In *Inner
}
` + ecsEntity("Unit", "\tOuter *Outer") + `
type Game struct {
` + fields + `
}
func (w *Game) EcsWorldId() ecs.WorldT { return 0 }
`
}

// A world that declares an entity must declare what its components create
// with gog:"new" (D65).
func TestWorldUndeclaredCreated(t *testing.T) {
	pkg := check(t, worldSrc("\tUnit UnitStorage"))
	err := checkWorlds(pkg)
	if err == nil {
		t.Fatal("a world without the entity its entity creates is accepted")
	}
	want := `world Game: Unit creates Draw (Inner.Call gog:"new"); declare Draw in Game (D65)`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q, want %q", err, want)
	}
}

// The error is at the world, as every other one is at what it is about.
func TestWorldErrorPosition(t *testing.T) {
	src := worldSrc("\tUnit UnitStorage")
	line := 1 + strings.Count(src[:strings.Index(src, "type Game struct")], "\n")
	wantError(t, src, fmt.Sprintf("p: p.go:%d:6: world Game: Unit creates Draw", line))
}

func TestWorldDeclaresCreated(t *testing.T) {
	pkg := check(t, worldSrc("\tUnit UnitStorage\n\tDraw DrawStorage"))
	if err := checkWorlds(pkg); err != nil {
		t.Fatalf("checkWorlds: %v", err)
	}
}

// A reference and a slice of owned refs create nothing; a struct without
// EcsWorldId is not a world.
func TestWorldOnlyNewCreates(t *testing.T) {
	src := strings.Replace(worldSrc("\tUnit UnitStorage"), "func (w *Game) EcsWorldId() ecs.WorldT { return 0 }\n", "", 1)
	if err := checkWorlds(check(t, src)); err != nil {
		t.Fatalf("a struct without EcsWorldId is checked as a world: %v", err)
	}
	src = strings.Replace(worldSrc("\tUnit UnitStorage"), "`gog:\"new\"`", "", 1)
	if err := checkWorlds(check(t, src)); err != nil {
		t.Fatalf("a ref without gog:\"new\" creates an entity: %v", err)
	}
}
