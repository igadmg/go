// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"fmt"
	"strings"
)

// goneExt is the extension of GONE source files. go/build lists them in
// Package.GoneFiles; only the GONE compiler reads them. Their header (package
// clause, imports, //go:build lines) is plain Go, so go/build reads it as for
// a .go file; the rest is GONE syntax, which go/parser does not parse.
const goneExt = ".gone"

// goneFileError reports why a .gone file cannot be part of a package, or nil.
func goneFileError(name string, isTest, isCgo bool) error {
	if isTest || strings.HasSuffix(name, "_test"+goneExt) {
		return fmt.Errorf("%s: tests in .gone files are not supported; write them in _test.go files", name)
	}
	if isCgo {
		return fmt.Errorf("%s: import \"C\" is not supported in .gone files", name)
	}
	return nil
}
