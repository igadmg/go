// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"os"

	"cmd/internal/gonetext"
)

// goneFile is a file on its way through gofmt that is not to be formatted just
// as Go (D149); nil for one that is.
type goneFile struct {
	decls bool // it is a .gone file, and form is that of its declarations
	form  gonetext.Form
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
	if f.decls {
		src, f.form = gonetext.ToGo(src)
		return src, f
	}
	if f.crlf && os.Getenv(keepEOLEnv) != "" {
		return src, f
	}
	return src, nil
}

// goToGone undoes goneToGo in res, the formatted text.
func (f *goneFile) goToGone(res []byte) ([]byte, error) {
	if f == nil {
		return res, nil
	}
	if f.decls {
		var err error
		if res, err = f.form.ToGone(res); err != nil {
			return nil, err
		}
	}
	if f.crlf {
		res = bytes.ReplaceAll(res, []byte("\n"), []byte("\r\n"))
	}
	return res, nil
}
