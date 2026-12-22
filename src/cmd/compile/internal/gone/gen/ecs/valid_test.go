// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// wantErrors fails unless every wanted text is in an error of its own.
func wantErrors(t *testing.T, errs []string, want ...string) {
	t.Helper()
	if len(errs) != len(want) {
		t.Errorf("errors = %q, want %d", errs, len(want))
		return
	}
	for i := range want {
		if !strings.Contains(errs[i], want[i]) {
			t.Errorf("error %q does not contain %q", errs[i], want[i])
		}
	}
}

// R70: an heir in a file that imports the package of the base's component
// under another name, or not at all.
func TestHeirInOtherFile(t *testing.T) {
	base := `package demo

import (
	"ecs"
	b "x/base"
)

type Base entity { Label *b.Label }
`
	for _, tt := range []struct{ name, heir, want string }{
		{"no import", "import \"ecs\"\n", "_gone__base.Label"},
		{"other name", "import (\n\t\"ecs\"\n\tbb \"x/base\"\n)\n\nvar _ bb.Label\n", "bb.Label"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, errs := generateFiles(t, baseImports, base, "package demo\n\n"+tt.heir+"\ntype Heir entity { Base }\n")
			wantErrors(t, errs)
			if want := "compLabel ecs.ComponentStorage[" + tt.want + "]"; !strings.Contains(out, want) {
				t.Errorf("no %q in\n%s", want, out)
			}
		})
	}

	// The base itself is imported by another file of the package.
	out, errs := generateFiles(t, baseImports, `package demo

import (
	"ecs"
	b "x/base"
)

type Middle entity { b.Widget }
`, "package demo\n\nimport \"ecs\"\n\ntype Heir entity { Middle }\n")
	wantErrors(t, errs)
	for _, want := range []string{"func (s *MiddleStorage) AsWidget(id ecs.Id) (b.Widget, bool)", "func (s *HeirStorage) AsWidget(id ecs.Id) (_gone__base.Widget, bool)"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// R70: what an accessor of this package cannot name gets none.
func TestImportedAccessorsOutOfReach(t *testing.T) {
	intField := func(name string, exported bool) gone.ImportedField {
		return gone.ImportedField{Name: name, Exported: exported, Tag: `ecs:"a"`, Type: "int"}
	}
	imports := fakeImports{
		"x/base.Cam": {PkgName: "base", Fields: []gone.ImportedField{
			intField("Zoom", true),
			intField("zoomFn", false),
			{Name: "Kind", Exported: true, Tag: `ecs:"a"`, Type: "[]x/base.kind", TypePackages: []gone.ImportedPackage{{Path: "x/base", Name: "base"}}},
			{Name: "inner", Embedded: true, TypePath: "x/base", TypePkgName: "base", TypeName: "inner"},
		}},
		"x/base.inner": {PkgName: "base", Fields: []gone.ImportedField{intField("Deep", true)}},
	}
	out, errs := eventSource(t, imports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype E entity { Cam *base.Cam }\n")
	wantErrors(t, errs)
	if !strings.Contains(out, "func (e E) Zoom() int") {
		t.Errorf("no accessor of the exported field:\n%s", out)
	}
	for _, bad := range []string{"ZoomFn", "Kind()", "Deep()"} {
		if strings.Contains(out, bad) {
			t.Errorf("generated %s", bad)
		}
	}
}

// R70: a DTO field takes the name of a method of the DTO.
func TestDtoFieldNamedAsMethod(t *testing.T) {
	out, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype C struct {\n\tDebug bool `ecs:\"dto\"`\n}\n\ntype D struct {\n\tJSON string `ecs:\"dto\"`\n}\n\ntype E entity {\n\tC *C `ecs:\"save\"`\n\tD *D `ecs:\"save\"`\n}\n")
	wantErrors(t, errs)
	for want, there := range map[string]bool{
		"func (d CDto) JSON()": true, "func (d CDto) Debug()": false,
		"func (d DDto) JSON()": false, "func (d DDto) Debug()": true,
	} {
		if strings.Contains(out, want) != there {
			t.Errorf("%s generated: %v, want %v", want, !there, there)
		}
	}
}

// R70: two storages of one entity type in a world. Two queues of one event
// type are fine: they are not found by type.
func TestWorldListsEntityTwice(t *testing.T) {
	_, errs := eventSource(t, baseImports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype C struct{ N int }\n\ntype E entity { C *C }\n\ntype Ping struct {\n\tecs.MetaTag `ecs:\"event\"`\n}\n\ntype W world {\n\tA E\n\tB E\n\tP Ping\n\tQ Ping\n\tU base.Widget\n\tV base.Widget\n}\n")
	wantErrors(t, errs, "world W lists entity E twice, as A and as B", "world W lists entity base.Widget twice, as U and as V")
}

// R72: what a query does not do is an error, not a query without rows.
func TestQueryErrors(t *testing.T) {
	for _, tt := range []struct{ name, query, want string }{
		{"absent", "Pos *Pos\n\tHP *HP `ecs:\"absent\"`", `ecs:"absent" is not implemented`},
		{"by value", "Pos Pos", "query Q field Pos must be a pointer: *Pos"},
		{"embedded query", "Other\n\tHP *HP", "query Q embeds Other"},
		{"embedded component", "*Pos\n\tHP *HP", "query Q embeds *Pos"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Pos struct{ X int }\n\ntype HP struct{ N int }\n\ntype E entity {\n\tPos *Pos\n\tHP *HP\n}\n\ntype Other query { Pos *Pos }\n\ntype Q query {\n\t"+tt.query+"\n}\n")
			wantErrors(t, errs, tt.want)
		})
	}
	_, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Pos struct{ X int }\n\ntype Q query {\n\tecs.Query\n\tPos *Pos\n}\n")
	wantErrors(t, errs)
}

// R73: a generic that keeps its parameter in a container, or in another
// generic, and is declared in another file than its instance.
func TestWorldDataInGenerics(t *testing.T) {
	generics := `package demo

type Box[T any] struct{ V T }

type List[T any] struct{ L []T }

type Pair[K comparable, V any] struct {
	m map[K][2]V
}

type Nest[T any] struct {
	in  List[Box[T]]
	own Tree[T]
}

type Tree[T any] struct {
	v    T
	kids []Tree[T]
}

type Behind[T any] struct{ p *T }
`
	for _, tt := range []struct {
		field, want string
	}{
		{"Box[e.Id]", "raw ecs.Id"},
		{"List[e.Id]", "raw ecs.Id"},
		{"List[Unit]", "Unit is an entity handle"},
		{"Pair[int, Unit]", "Unit is an entity handle"},
		{"Pair[e.Id, int]", "raw ecs.Id"},
		{"Nest[e.Id]", "raw ecs.Id"},
		{"Nest[[]Unit]", "Unit is an entity handle"},
		{"Behind[Unit]", ""},
		{"List[e.Ref[Unit]]", ""},
		{"Nest[int]", ""},
	} {
		t.Run(tt.field, func(t *testing.T) {
			_, errs := generateFiles(t, nil, generics, "package demo\n\nimport e \"ecs\"\n\ntype Pos struct{ X int }\n\ntype Unit entity { Pos *Pos }\n\ntype Holder struct {\n\tf "+tt.field+"\n}\n\ntype H entity { H *Holder }\n")
			if tt.want == "" {
				wantErrors(t, errs)
			} else {
				wantErrors(t, errs, tt.want)
			}
		})
	}
}

// R74: an heir that saves the component its base does not keeps the refs
// that Load restored, and the user's method of an entity does not take the
// one of the storage away.
func TestClearSaveRefsInherited(t *testing.T) {
	const src = "package demo\n\nimport \"ecs\"\n\ntype Pos struct {\n\tX int `ecs:\"dto\"`\n}\n\ntype Link struct{ To ecs.Ref[Unit] }\n\ntype SavedLink struct {\n\tLink\n\tN int `ecs:\"dto\"`\n}\n\ntype Unit entity { Pos *Pos }\n\ntype Base entity {\n\tLink *Link `ecs:\"virtual\"`\n}\n\ntype Heir entity {\n\tBase\n\tLink *SavedLink `ecs:\"save\"`\n}\n"
	out, errs := eventSource(t, nil, src)
	wantErrors(t, errs)
	if got := funcOf(out, "func (e Heir) ClearSaveRefs()"); !strings.HasPrefix(got, "func (e Heir) ClearSaveRefs() {}") {
		t.Errorf("Heir has %q, want an empty method", got)
	}
	if got := funcOf(out, "func (e Base) ClearSaveRefs()"); !strings.Contains(got, "e.Link.ClearSaveRefs()") {
		t.Errorf("Base has %q", got)
	}

	out, errs = eventSource(t, nil, src+"\nfunc (e Base) ClearSaveRefs() {}\n")
	wantErrors(t, errs)
	if strings.Contains(out, "func (e Base) ClearSaveRefs()") || !strings.Contains(out, "func (s *BaseStorage) ClearSaveRefs()") {
		t.Error("the user's method of Base must replace the generated one, not the storage's")
	}
	if strings.Contains(out, "func (e Heir) ClearSaveRefs()") {
		t.Error("Heir must inherit the user's method")
	}
}

// R75: an accessor the user declared on the base is the heir's too.
func TestHeirKeepsUserAccessor(t *testing.T) {
	out, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Pos struct {\n\tX int `ecs:\"a\"`\n}\n\ntype Base entity { Pos *Pos }\n\ntype Heir entity { Base }\n\nfunc (b Base) X() int { return 100 }\n")
	wantErrors(t, errs)
	if strings.Contains(out, "func (e Heir) X()") || !strings.Contains(out, "func (e Heir) SetX(") {
		t.Errorf("Heir must inherit X and have SetX:\n%s", out)
	}

	// The base of another package has the method in its export data.
	imports := fakeImports{
		"x/base.Widget": {PkgName: "base", Methods: []string{"Text"}, Fields: []gone.ImportedField{entityMarker(), compField("Label", "Label", `ecs:"virtual"`)}},
		"x/base.Label": {PkgName: "base", Fields: []gone.ImportedField{
			{Name: "Text", Exported: true, Tag: `ecs:"a"`, Type: "string"},
			{Name: "Size", Exported: true, Tag: `ecs:"a"`, Type: "int"},
		}},
	}
	out, errs = eventSource(t, imports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype Heir entity { base.Widget }\n")
	wantErrors(t, errs)
	if strings.Contains(out, "func (e Heir) Text()") || !strings.Contains(out, "func (e Heir) Size()") {
		t.Errorf("Heir must inherit Text and have Size:\n%s", out)
	}
}

// R77: a package that has only components gets their DTOs and descriptors.
func TestComponentsOnlyPackage(t *testing.T) {
	const src = "\n\ntype Pos struct {\n\tX int `ecs:\"dto\"`\n}\n\ntype Plain struct{ N int }\n"
	f := parse(t, "package demo\n\nimport _ \"ecs\""+src)
	if !New().Applicable([]*syntax.File{f}) {
		t.Fatal("not applicable")
	}
	out, errs := eventSource(t, nil, "package demo\n\nimport _ \"ecs\""+src)
	wantErrors(t, errs)
	for _, want := range []string{"type PosDto struct", "var Pos_Type = ", "var _PosDesc = ", "func RegisterWorld()", "RegisterComponents(EcsPackage"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "Plain") {
		t.Error("Plain has no DTO and is used by nothing here")
	}
	// Without the import the tags are only tags.
	if New().Applicable([]*syntax.File{parse(t, "package demo"+src)}) {
		t.Error("applicable without ecs")
	}
}
