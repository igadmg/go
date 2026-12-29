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

// D114: a query says what it only reads: the accessors that write are left
// out, and a task gets its barriers from EcsAccess.
func TestQueryRead(t *testing.T) {
	out, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Place struct{ X int `ecs:\"a\"` }\n\ntype Goal struct{ Place }\n\ntype HP struct {\n\tN int `ecs:\"a\"`\n\tL []int `ecs:\"a\"`\n\tR ecs.Ref[E] `ecs:\"a\"`\n}\n\ntype Bag struct{}\n\ntype E entity {\n\tGoal *Goal\n\tHP *HP\n}\n\ntype Q query {\n\tGoal *Goal\n\tHP *HP `ecs:\"read\"`\n\t_ *Bag `ecs:\"absent\"`\n}\n")
	wantErrors(t, errs)
	for want, there := range map[string]bool{
		"func (q Q) X()": true, "func (q Q) SetX(": true,
		"func (q Q) N()": true, "func (q Q) SetN(": false,
		"func (q Q) GetL(": true, "func (q Q) AppendL(": false, "func (q Q) ResetL(": false,
		"func (q Q) WithR(": true, "func (q *Q) DisposeR(": false,
		"func (e E) SetN(":                true,
		`Goal", Write: true, Part: false`: true, `Place", Write: true, Part: true`: true, `HP", Write: false, Part: false`: true, `Bag", Write`: false,
	} {
		if strings.Contains(out, want) != there {
			t.Errorf("%s generated: %v, want %v\n%s", want, !there, there, out)
		}
	}
	_, errs = eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype HP struct{ N int }\n\ntype E entity { HP *HP `ecs:\"read\"` }\n")
	wantErrors(t, errs, `entity E field HP: ecs:"read" applies to query fields`)
}

// D130: a query field by value is a copy of the component, which is only read.
func TestQueryValue(t *testing.T) {
	source := func(field string) string {
		return "package demo\n\nimport \"ecs\"\n\ntype Place struct{ X int `ecs:\"a\"` }\n\ntype Goal struct{ Place }\n\ntype HP struct{ N int `ecs:\"a\"` }\n\ntype E entity {\n\tGoal *Goal\n\tHP *HP\n}\n\ntype Q query {\n\tPlace *Place\n\t" + field + "\n}\n\ntype P query { Place Place }\n"
	}
	out, errs := eventSource(t, nil, source("HP HP"))
	wantErrors(t, errs)
	for want, there := range map[string]bool{
		"HP: *e.HP,": true, "Place: &e.Goal.Place,": true, "Place: e.Goal.Place,": true,
		"e.HP == nil": true, "return []any{q.Place, &q.HP}": true,
		"func (q Q) N()": true, "func (q Q) SetN(": false,
		"func (q P) X()": true, "func (q P) SetX(": false,
		`Name: "HP", Type: "HP",`:          true,
		`HP", Write: false, Part: false`:   true,
		`Place", Write: true, Part: false`: true, `Place", Write: false, Part: false`: true,
	} {
		if strings.Contains(out, want) != there {
			t.Errorf("%s generated: %v, want %v\n%s", want, !there, there, out)
		}
	}
}

// R72: what a query does not do is an error, not a query without rows.
func TestQueryErrors(t *testing.T) {
	for _, tt := range []struct{ name, query, want string }{
		{"absent and optional", "Pos *Pos\n\tHP *HP `ecs:\"absent, optional\"`", `query Q field HP is both ecs:"absent" and ecs:"optional"`},
		{"absent and read", "Pos *Pos\n\tHP *HP `ecs:\"absent, read\"`", `query Q field HP is both ecs:"absent" and ecs:"read"`},
		{"blank", "Pos *Pos\n\t_ *HP", `query Q: only an ecs:"absent" field may be blank`},
		{"absent by value", "Pos *Pos\n\tHP HP `ecs:\"absent\"`", "query Q field HP must be a pointer: *HP"},
		{"optional by value", "Pos *Pos\n\tHP HP `ecs:\"optional\"`", "query Q field HP must be a pointer: *HP with ecs:\"read\""},
		{"read by value", "Pos *Pos\n\tHP HP `ecs:\"read\"`", "query Q field HP: a value is only read as it is"},
		{"not a component", "Pos *Pos\n\tN int", "query Q field N is not a component"},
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

// An absent field leaves out the entities with the component, embedded or
// not. The row has nil there and no accessors of it.
func TestQueryAbsent(t *testing.T) {
	out, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Pos struct{ X int }\n\ntype HP struct {\n\tN int `ecs:\"a\"`\n}\n\ntype Armor struct{ HP }\n\n"+
		"type Plain entity { Pos *Pos }\n\ntype Alive entity {\n\tPos *Pos\n\tHP *HP\n}\n\ntype Tank entity {\n\tPos *Pos\n\tArmor *Armor\n}\n\n"+
		"type Named query {\n\tPos *Pos\n\tHP *HP `ecs:\"absent\"`\n}\n\ntype Blank query {\n\tPos *Pos\n\t_ *HP `ecs:\"absent\"`\n\t_ *Armor `ecs:\"absent\"`\n}\n")
	wantErrors(t, errs)
	for _, name := range []string{"Named", "Blank"} {
		if !strings.Contains(out, "func Each"+name+"(s0 *PlainStorage) ") {
			t.Errorf("%s must find Plain only", name)
		}
	}
	if strings.Contains(out, "func (q Named) N()") || !strings.Contains(out, "func (e Alive) N()") {
		t.Error("an absent component has no accessors in the row")
	}
	if !strings.Contains(out, "return []any{q.Pos, (*HP)(nil), (*Armor)(nil)}") {
		t.Errorf("EcsFields of Blank:\n%s", funcOf(out, "func (q Blank) EcsFields()"))
	}
}

// Two fields of one component would share its column: a write to one changes
// the other (D107). Another type, even one that only embeds the component, has
// a column of its own.
func TestEntityFieldsOfOneComponent(t *testing.T) {
	const both = "entity Unit: fields Pos and Target are both *Pos"
	for _, tt := range []struct {
		name, decls string
		want        []string
	}{
		{"two fields", "type Unit entity {\n\tPos *Pos\n\tTarget *Pos\n}", []string{both}},
		{"one line", "type Unit entity { Pos, Target *Pos }", []string{both}},
		{"three fields", "type Unit entity { Pos, Target, Home *Pos }", []string{both, "fields Pos and Home are both"}},
		{"alias", "type Place = Pos\n\ntype Unit entity {\n\tPos *Pos\n\tTarget *Place\n}", []string{both}},
		{"imported", "type Unit entity {\n\tA *base.C\n\tB *base.C\n}", []string{"entity Unit: fields A and B are both *base.C"}},
		{"of the base", "type Base entity { Pos *Pos }\n\ntype Unit entity {\n\tBase\n\tTarget *Pos\n}", []string{both}},
		{"once for a base", "type Unit entity { Pos, Target *Pos }\n\ntype Heir entity { Unit }", []string{both}},
		{"fixed in an abstract base", "type Unit entity {\n\tPos, Target *Pos\n\tHP *HP `ecs:\"abstract\"`\n}\n\ntype Heir entity {\n\tUnit\n\tHP *HP\n}", []string{both}},
		{"left by an abstract base", "type Base entity {\n\tPos *Pos\n\tTarget *Pos `ecs:\"virtual\"`\n\tHP *HP `ecs:\"abstract\"`\n}\n\ntype Unit entity {\n\tBase\n\tHP *HP\n}", []string{both}},

		{"embeds it", "type Goal struct{ Pos }\n\ntype Unit entity {\n\tPos *Pos\n\tTarget *Goal\n}", nil},
		{"two that embed it", "type Goal struct{ Pos }\n\ntype Home struct{ Pos }\n\ntype Unit entity {\n\tA *Goal\n\tB *Home\n}", nil},
		{"override", "type Goal struct{ Pos }\n\ntype Base entity {\n\tPos *Pos\n\tTarget *Pos `ecs:\"abstract\"`\n}\n\ntype Unit entity {\n\tBase\n\tTarget *Goal\n}", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := eventSource(t, baseImports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\nvar _ base.C\n\ntype Pos struct{ X int }\n\ntype HP struct{ N int }\n\n"+tt.decls+"\n")
			wantErrors(t, errs, tt.want...)
		})
	}
}
