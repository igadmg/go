// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"cmd/go/internal/load"
)

// goneStateFiles are files the GONE ECS generator keeps next to the package
// sources (and in version control). The compiler reads the schema manifest
// to number type versions and rewrites both files after generation.
var goneStateFiles = []string{
	"0.gone_schema.json",
	"0.gone_meta.json",
}

// goneActionInputs adds the GONE state files of p to the compile action ID.
//
// The compiler reads 0.gone_schema.json, so the compiled package depends on
// it like on a source file: a changed manifest (a merge, a checkout of only
// the manifest) must not reuse an object built with other versions. Both
// files are also outputs of the compile, which a cache hit skips: hashing
// them (or their absence) recompiles a package whose file was deleted or is
// stale, and so writes it again. After a compile changes a file, the next
// build recompiles once and is stable from then on.
//
// The files are read and hashed on every call, not through b.fileHash
// (DF3): cache.FileHash remembers a hash per path for the life of the go
// command, while one go test compiles p and then p [p.test], and the first
// compile may rewrite the manifest that the second one reads.
func (b *Builder) goneActionInputs(h io.Writer, p *load.Package) {
	for _, name := range goneStateFiles {
		data, err := os.ReadFile(filepath.Join(p.Dir, name))
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "gone %s %x\n", name, sha256.Sum256(data))
	}
}
