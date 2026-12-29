// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"go/token"
	"os"

	"cmd/internal/gonetext"
)

// A .gone file is formatted as Go (D149): its declarations are written as
// structs for the parser and the printer, and get their words back in the
// result. The width of a bits field becomes a struct tag, which stands in the
// same place and is as long:
//
//	type Id bits {            type Id struct {
//		Type  TypeT : 15          Type  TypeT `15`
//		World uint8 : 4           World uint8 `4`
//	}                         }

// goneFile is a file on its way through gofmt that is not to be formatted just
// as Go; nil for one that is.
type goneFile struct {
	decls bool // it is a .gone file
	// words has, for each struct type after a name in the order of the text,
	// the GONE word it stands for, or "" for a struct of the source. The
	// printer keeps that order.
	words []string
	// crlf keeps the line ends of the file, which gofmt makes "\n". That
	// would rewrite all of a Windows checkout with core.autocrlf.
	crlf bool
}

// keepEOLEnv is set by gone fmt: Go files keep their line ends too. By itself
// gofmt does with a Go file what it always did.
const keepEOLEnv = "GONE_FMT_KEEP_EOL"

// goneToGo returns the Go to format for the file with the given name and text,
// and what is needed to undo it.
func goneToGo(name string, src []byte) ([]byte, *goneFile) {
	f := &goneFile{decls: gonetext.IsFile(name), crlf: bytes.Contains(src, []byte("\r\n"))}
	if !f.decls {
		if f.crlf && os.Getenv(keepEOLEnv) != "" {
			return src, f
		}
		return src, nil
	}
	toks := gonetext.Tokens(src)
	decls := gonetext.Decls(src, toks)
	var out []byte
	done := 0
	replace := func(start, end int, text string) {
		out = append(append(out, src[done:start]...), text...)
		done = end
	}
	for i := range toks {
		if len(decls) > 0 && decls[0].Keyword == i {
			d := decls[0]
			decls = decls[1:]
			word := string(src[toks[i].Start:toks[i].End])
			f.words = append(f.words, word)
			replace(toks[i].Start, toks[i].End, "struct")
			for j := d.Lbrace + 1; word == "bits" && j+1 < d.Rbrace; j++ {
				colon, width := toks[j], toks[j+1]
				// A comment between them has no place in a tag: the parser
				// reports the colon then.
				if colon.Tok == token.COLON && width.Tok == token.INT && len(bytes.TrimSpace(src[colon.End:width.Start])) == 0 {
					replace(colon.Start, width.End, "`"+string(src[width.Start:width.End])+"`")
				}
			}
		} else if namedStruct(toks, i) {
			f.words = append(f.words, "")
		}
	}
	return append(out, src[done:]...), f
}

// namedStruct reports whether toks[i] is the struct of "name struct {".
func namedStruct(toks []gonetext.Token, i int) bool {
	return toks[i].Tok == token.STRUCT && i > 0 && toks[i-1].Tok == token.IDENT
}

// goToGone undoes goneToGo in res, the formatted text.
func (f *goneFile) goToGone(res []byte) ([]byte, error) {
	if f == nil {
		return res, nil
	}
	if f.decls {
		var err error
		if res, err = f.restore(res); err != nil {
			return nil, err
		}
	}
	if f.crlf {
		res = bytes.ReplaceAll(res, []byte("\n"), []byte("\r\n"))
	}
	return res, nil
}

// restore writes the GONE declarations back.
func (f *goneFile) restore(res []byte) ([]byte, error) {
	toks := gonetext.Tokens(res)
	words := f.words
	var out []byte
	done := 0
	replace := func(start, end int, text string) {
		out = append(append(out, res[done:start]...), text...)
		done = end
	}
	for i := range toks {
		if !namedStruct(toks, i) {
			continue
		}
		if len(words) == 0 {
			return nil, fmt.Errorf("internal error: more struct types in the formatted text of a .gone file")
		}
		word := words[0]
		words = words[1:]
		if word == "" {
			continue
		}
		replace(toks[i].Start, toks[i].End, word)
		if i+1 < len(toks) && toks[i+1].Start == toks[i].End {
			replace(done, done, " ") // struct{ X } on one line
		}
		if word != "bits" {
			continue
		}
		for j := i + 2; j < len(toks) && toks[j].Tok != token.RBRACE; j++ {
			// Any other tag is of the source, which does not compile with it.
			if lit := res[toks[j].Start:toks[j].End]; toks[j].Tok == token.STRING && lit[0] == '`' && '0' <= lit[1] && lit[1] <= '9' {
				replace(toks[j].Start, toks[j].End, ": "+string(bytes.Trim(lit, "`")))
			}
		}
	}
	if len(words) != 0 {
		return nil, fmt.Errorf("internal error: fewer struct types in the formatted text of a .gone file")
	}
	return append(out, res[done:]...), nil
}
