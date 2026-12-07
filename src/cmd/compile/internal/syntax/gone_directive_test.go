// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syntax

import (
	"strings"
	"testing"
)

// //gone: directives reach File.Comments in Gone mode (.gone files), without
// SaveComments; other comments and //go: directives do not.
func TestGoneDirectiveComments(t *testing.T) {
	const src = `package p

// doc comment
//gone:operator +
//go:noinline
func (v V) Add(o V) V { return v } //gone:operator - (trailing)

//gonex: not a directive
//go:nosplit
//gone not a directive either
/*gone:operator * (block comments are not directives)*/
func f() {}
`
	var pragmas []string
	f, err := Parse(NewFileBase("p.gone"), strings.NewReader(src), func(err error) { t.Error(err) },
		func(pos Pos, blank bool, text string, old Pragma) Pragma {
			pragmas = append(pragmas, text)
			return old
		}, Gone)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, c := range f.Comments {
		got = append(got, c.Text)
		if c.Text == "gone:operator +" && (!c.Blank || c.Pos.Line() != 4) {
			t.Errorf("directive at %v, blank=%v; want line 4 on its own line", c.Pos, c.Blank)
		}
		if strings.HasPrefix(c.Text, "gone:operator -") && c.Blank {
			t.Errorf("trailing directive reported as on its own line")
		}
	}
	want := []string{"gone:operator +", "gone:operator - (trailing)"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("File.Comments = %q, want %q", got, want)
	}

	// //go: directives still go to the pragma handler, //gone: ones do not.
	if strings.Join(pragmas, "|") != "go:noinline|go:nosplit" {
		t.Errorf("pragmas = %q", pragmas)
	}
}

func TestGoneDirectiveNoComments(t *testing.T) {
	f, err := Parse(NewFileBase("p.go"), strings.NewReader("package p\n\n// plain\nfunc f() {}\n"), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if f.Comments != nil {
		t.Errorf("File.Comments = %v, want nil", f.Comments)
	}
}

// In a plain .go file a //gone: line is an ordinary comment: it reaches
// neither File.Comments nor the pragma handler.
func TestGoneDirectivePlainGo(t *testing.T) {
	const src = `package p

//gone:operator +
func (v V) Add(o V) V { return v }
`
	var pragmas []string
	f, err := Parse(NewFileBase("p.go"), strings.NewReader(src), func(err error) { t.Error(err) },
		func(pos Pos, blank bool, text string, old Pragma) Pragma {
			pragmas = append(pragmas, text)
			return old
		}, CheckBranches)
	if err != nil {
		t.Fatal(err)
	}
	if f.Comments != nil {
		t.Errorf("File.Comments = %v, want nil", f.Comments)
	}
	if pragmas != nil {
		t.Errorf("pragmas = %q, want none", pragmas)
	}
}

// With SaveComments (how the compiler parses .gone files) the scanner reports
// every comment, block comments too; still only //gone: line comments of a
// .gone file are directives, and /*go:...*/ is not a pragma (O8).
func TestGoneDirectiveSaveComments(t *testing.T) {
	const src = `package p

/*gone:operator * (block)*/
/*go:noinline*/
//gone:operator +
//go:nosplit
func (v V) Add(o V) V { return v }
`
	parse := func(name string, mode Mode) (*File, []string) {
		var pragmas []string
		f, err := Parse(NewFileBase(name), strings.NewReader(src), func(err error) { t.Error(err) },
			func(pos Pos, blank bool, text string, old Pragma) Pragma {
				pragmas = append(pragmas, text)
				return old
			}, mode)
		if err != nil {
			t.Fatal(err)
		}
		return f, pragmas
	}

	f, pragmas := parse("p.gone", SaveComments|Gone)
	var dirs []string
	for _, c := range f.Comments {
		if c.Directive {
			dirs = append(dirs, c.Text)
			if c.Func == nil {
				t.Errorf("directive %q not attached", c.Text)
			}
		}
	}
	if strings.Join(dirs, "|") != "gone:operator +" {
		t.Errorf("directives = %q, want only the line comment", dirs)
	}
	if len(f.Comments) != 4 {
		t.Errorf("File.Comments has %d comments, want all 4", len(f.Comments))
	}
	if strings.Join(pragmas, "|") != "go:nosplit" {
		t.Errorf("pragmas = %q, want only //go:nosplit", pragmas)
	}

	// In a .go file //gone: is an ordinary comment.
	f, _ = parse("p.go", SaveComments)
	for _, c := range f.Comments {
		if c.Directive {
			t.Errorf("directive %q in a .go file", c.Text)
		}
	}
}
