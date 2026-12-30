// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"os"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
	"cmd/internal/gonetest"
)

// D153: the generated declarations are at the lines of the file that shows
// them; the user's ones stay.
func TestWriteDebugSources(t *testing.T) {
	src := mustParse(t, `package p

import "fmt"

type X struct {
	A int
}

func (x X) User() { fmt.Println(x) }
`)
	file := src.Pos().RelFilename()
	decls, err := ParseGenerated("package p\n\n" +
		"//line " + file + ":5\n" +
		"func (x X) Print() {\n\tfmt.Println(x)\n}\n\n" +
		"const (\n\tC0 = iota\n\tC1\n)\n\n" +
		"//line " + file + ":6\n" +
		"func (x X) GetA() int {\n\treturn x.A\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	user := len(src.DeclList)
	src.DeclList = append(src.DeclList, decls...)
	p := NewPlan([]*syntax.File{src})
	p.PkgPath = "example.com/p"
	p.generated = decls

	dir := gonetest.TempDir(t)
	sources, err := p.WriteDebugSources(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Generated()) != len(decls) || len(src.DeclList) != user+len(decls) {
		t.Fatalf("%d generated of %d declarations, want %d of %d", len(p.Generated()), len(src.DeclList), len(decls), user+len(decls))
	}
	for i, d := range src.DeclList[:user] {
		if d.Pos().RelFilename() != file {
			t.Errorf("declaration %d of the user moved to %v", i, d.Pos())
		}
	}

	// lineAt returns the text at pos, in the file on disk.
	lineAt := func(pos syntax.Pos) string {
		data, err := os.ReadFile(pos.RelFilename())
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(strings.Split(string(data), "\n")[pos.RelLine()-1])
	}
	funcs := map[string]*syntax.FuncDecl{}
	for i, d := range p.Generated() {
		if d != src.DeclList[user+i] {
			t.Errorf("generated declaration %d is not the one in the file", i)
		}
		if fd, ok := d.(*syntax.FuncDecl); ok {
			funcs[fd.Name.Value] = fd
		}
	}
	for name, want := range map[string]string{"Print": "fmt.Println(x)", "GetA": "return x.A"} {
		body := funcs[name].Body.List[0].Pos()
		if got := lineAt(body); got != want {
			t.Errorf("the body of %s is at %q, want %q", name, got, want)
		}
		if pos := sources.SourcePos(body); pos.RelFilename() != file {
			t.Errorf("SourcePos in %s = %v, want one in %s", name, pos, file)
		}
	}
	if got := lineAt(funcs["Print"].Pos()); got != "func (x X) Print() {" {
		t.Errorf("Print is at %q", got)
	}
	// No declaration starts at the line of the field A.
	if pos := funcs["GetA"].Pos(); pos.RelFilename() != file || pos.RelLine() != 6 {
		t.Errorf("GetA is at %v, want the line of the field", pos)
	}
	if pos := src.DeclList[1].Pos(); sources.SourcePos(pos) != pos {
		t.Errorf("SourcePos moved %v", pos)
	}
}
