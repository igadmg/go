// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package objabi

import (
	"fmt"
	"strings"
)

// GonePathName turns an import path, or the name of a generator, into the
// name of one directory: "/" becomes "_". Different paths get different
// names, on a file system that folds case too (R49): "!" escapes what the
// path itself must not bring in, as the go command does in its module
// cache. "_" is "!_", an upper-case letter "!" and the lower-case one, and a
// byte that file names or the go command treat specially "!!" and two hex
// digits.
//
// The compiler names the directories of -gone-materialize, -gone-dump-gen
// and -gone-dump-schema so, the gone driver reads them and names its own.
func GonePathName(path string) string {
	if path == "" {
		return "pkg" // a compile without -p
	}
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		switch c := path[i]; {
		case c == '/':
			b.WriteByte('_')
		case c == '_':
			b.WriteString("!_")
		case 'A' <= c && c <= 'Z':
			b.WriteByte('!')
			b.WriteByte(c - 'A' + 'a')
		case c <= ' ' || c == 0x7f || strings.IndexByte(`!"*:<>?@\|`, c) >= 0:
			fmt.Fprintf(&b, "!!%02x", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
