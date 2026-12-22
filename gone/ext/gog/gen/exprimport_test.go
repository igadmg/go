// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"gone.ext/sdk"
)

// generateFiles generates the package p of the files srcs, whose first
// comes with the entities, and type-checks nothing of the result.
func generateFiles(t *testing.T, srcs ...string) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for i, src := range srcs {
		f, err := parser.ParseFile(fset, fmt.Sprintf("p%d.go", i), src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("p", fset, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := generatePackage(&toolsPackage{Name: "p", Types: pkg, Syntax: files}, collectEntities(pkg))
	return strings.ReplaceAll(out, sdk.OuterPrefix, ""), err
}

// A name in a tag means what it does in the file of the tag, whatever the
// other files import by it (R103).
func TestTagNames(t *testing.T) {
	const comp = "package p\n\nimport \"time\"\n" + `
type C struct{ D time.Duration }
func (c *C) Init(d time.Duration, x int) { c.D = d }
func (c *C) PrepareAt(d time.Duration) {}
`
	entity := func(imports, tag string) string {
		return "package p\n\nimport \"ecs\"\n" + imports + ecsEntity("E", "\tC *C `gog:\""+tag+"\"`")
	}
	for _, tt := range []struct {
		name, imports, tag string
		others             []string
		want               string
	}{
		{"other files disagree on another name", "import \"time\"\nvar _ time.Duration\n", "new: 'time.Second, #1'",
			[]string{"package p\nimport \"text/template\"\nvar _ template.Template\n", "package p\nimport \"html/template\"\nvar _ template.Template\n"},
			"e.C.Init(time.Second, 1)"},
		{"other files disagree on this name", "import \"time\"\nvar _ time.Duration\n", "new: 'time.Second, #1'",
			[]string{"package p\nimport time \"strings\"\nvar _ time.Builder\n"},
			"e.C.Init(time.Second, 1)"},
		{"import name", "import tm \"time\"\nvar _ tm.Duration\n", "new: 'tm.Second, #1'", nil, "e.C.Init(time.Second, 1)"},
		{"dot import", "import . \"time\"\nvar _ Duration\n", "new: '#Second, #int(Second.Seconds())'", nil, "e.C.Init(time.Second, int(time.Second.Seconds()))"},
		{"prepare", "import . \"time\"\nvar _ Duration\n", "new, prepare: { C: 'At(2*Second)' }", nil, "e.C.PrepareAt(2 * time.Second)"},
		{"field, not a package", "import \"time\"\nvar x struct{ time struct{ N int } }\nvar _ time.Duration\n", "new: '#0, #x.time.N'", nil, "e.C.Init(0, x.time.N)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := generateFiles(t, append([]string{entity(tt.imports, tt.tag), comp}, tt.others...)...)
			if err != nil {
				t.Fatal(err)
			}
			wantAll(t, out, tt.want)
			if strings.Contains(out, "template") || strings.Contains(out, "strings") {
				t.Errorf("imports of other files:\n%s", out)
			}
		})
	}
}

// Names of the generated file do not meet those of the package (R102).
func TestNameCollisions(t *testing.T) {
	src := "package p\n\nimport (\n\t\"ecs\"\n\tclock \"time\"\n)\n" + `
type time struct{}
type C struct{ D clock.Duration }
func (c *C) Init(pool int, d clock.Duration) {}
` + ecsEntity("Tile", "\tC *C `gog:\"new\"`") + ecsEntity("TileBlock", "\tC *C `gog:\"new\"`")
	out, err := generateFiles(t, src)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out,
		"timex \"time\"",
		"pool int, d timex.Duration) Tile {",
		"func NewFromPoolTile(s *TileStorage, _pool *ecs.RefPool, pool int, d timex.Duration) Tile {",
		"GetFromPoolOf[Tile](_pool, _TileType.Id)",
		"func NewTileBlock(s *TileBlockStorage, pool int,",
		"func NewTileBlockBlock(",
	)
	if n := strings.Count(out, "func NewTileBlock("); n != 1 {
		t.Errorf("NewTileBlock is declared %d times", n)
	}
}
