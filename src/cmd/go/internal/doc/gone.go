// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package doc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strings"

	"cmd/go/internal/load"
	"cmd/internal/gonetext"
)

// parseGoneFiles adds the .gone files of p to pkgs, a result of parser.ParseDir.
// They are read as the Go text of gofmt, where their declarations are structs;
// it returns the words of these by the name of the type, for restoreGone. What
// the compiler generates is not in the source and has no documentation (D151).
func parseGoneFiles(fset *token.FileSet, p *load.Package, pkgs map[string]*ast.Package) map[string]string {
	words := make(map[string]string)
	for _, name := range p.GoneFiles {
		name = filepath.Join(p.Dir, name)
		src, err := os.ReadFile(name)
		if err != nil {
			log.Fatal(err)
		}
		toks := gonetext.Tokens(src)
		for _, d := range gonetext.Decls(src, toks) {
			name, word := toks[d.Name], toks[d.Keyword]
			words[string(src[name.Start:name.End])] = string(src[word.Start:word.End])
		}
		text, _ := gonetext.ToGo(src)
		f, err := parser.ParseFile(fset, name+".go", text, parser.ParseComments) // go/doc takes no other name
		if err != nil {
			log.Fatal(strings.ReplaceAll(err.Error(), name+".go", name))
		}
		pkg := pkgs[f.Name.Name]
		if pkg == nil {
			pkg = &ast.Package{Name: f.Name.Name, Files: make(map[string]*ast.File)}
			pkgs[f.Name.Name] = pkg
		}
		// ast.MergePackageFiles takes the comments in the order of the keys, and
		// the printer needs them in that of the positions: after the Go files.
		pkg.Files["\uffff"+name] = f
	}
	return words
}

// typeWord returns the word after the name of a struct type in its
// declaration: "struct", or that of the GONE declaration it stands for.
func (pkg *Package) typeWord(name string) string {
	if word := pkg.goneWords[name]; word != "" {
		return word
	}
	return "struct"
}

// restoreGone gives the GONE declarations printed to the buffer since start
// their words back.
func (pkg *Package) restoreGone(start int) {
	if len(pkg.goneWords) == 0 {
		return
	}
	text := pkg.buf.Bytes()[start:]
	toks := gonetext.Tokens(text)
	var form gonetext.Form // one entry for each "name struct"
	depth := 0
	for i, t := range toks {
		switch t.Tok {
		case token.LBRACE, token.LPAREN:
			depth++
		case token.RBRACE, token.RPAREN:
			depth--
		case token.STRUCT:
			if i == 0 || toks[i-1].Tok != token.IDENT {
				continue
			}
			word := ""
			// Not a field or a parameter with the name of the type.
			if depth == 0 && i > 1 && toks[i-2].Tok == token.TYPE {
				word = pkg.goneWords[string(text[toks[i-1].Start:toks[i-1].End])]
			}
			form = append(form, word)
		}
	}
	res, err := form.ToGone(text)
	if err != nil {
		log.Fatal(err)
	}
	pkg.buf.Truncate(start)
	pkg.buf.Buffer.Write(res)
}

// bitsWidth returns the width of a field of a bits type as in the source, or "".
func (pkg *Package) bitsWidth(typ string, field *ast.Field) string {
	if pkg.goneWords[typ] != "bits" || field.Tag == nil {
		return ""
	}
	return " : " + strings.Trim(field.Tag.Value, "`")
}
