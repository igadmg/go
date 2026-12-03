// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modindex

import (
	"fmt"
	"strings"
)

// goneExt is the extension of GONE source files; it mirrors go/build, which
// lists them in Package.GoneFiles.
const goneExt = ".gone"

// goneFileError reports why a .gone file cannot be part of a package, or nil.
// Keep in sync with go/build.
func goneFileError(name string, isTest, isCgo bool) error {
	if isTest || strings.HasSuffix(name, "_test"+goneExt) {
		return fmt.Errorf("%s: tests in .gone files are not supported; write them in _test.go files", name)
	}
	if isCgo {
		return fmt.Errorf("%s: import \"C\" is not supported in .gone files", name)
	}
	return nil
}
