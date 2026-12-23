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
	"strings"
	"time"

	"cmd/go/internal/cache"
	"cmd/go/internal/cfg"
	"cmd/go/internal/load"
	"cmd/go/internal/str"
	"cmd/internal/buildid"
	"cmd/internal/objabi"
)

// goneStateFiles are files the GONE ECS generator keeps next to the package
// sources (and in version control). The compiler reads the schema manifest
// to number type versions and rewrites both files after generation.
var goneStateFiles = objabi.GoneStateFiles()

// goneActionInputs adds the GONE state files of p to the compile action ID
// and returns what it added for them, for goneOutputID.
//
// The compiler reads 0.gone_schema.json, so the compiled package depends on
// it like on a source file: a changed manifest (a merge, a checkout of only
// the manifest) must not reuse an object built with other versions. Both
// files are also outputs of the compile, which a cache hit skips: hashing
// them (or their absence) recompiles a package whose file was deleted or is
// stale, and so writes it again; goneOutputID sees to it that this is never
// a cache hit. After a compile changes a file, the next build recompiles
// once and is stable from then on.
//
// The files are read and hashed on every call, not through b.fileHash
// (DF3): cache.FileHash remembers a hash per path for the life of the go
// command, while one go test compiles p and then p [p.test], and the first
// compile may rewrite the manifest that the second one reads.
//
// A compile with a GONE dump flag (goneDumpFlags: -gone-dump-gen,
// -gone-dump-schema, -gone-materialize) is never a cache hit: a hit skips
// the compiler, so the dump would not be written (DF14).
func (b *Builder) goneActionInputs(h io.Writer, p *load.Package) string {
	state := goneStateSums(p)
	io.WriteString(h, state)
	if goneDumps(p.Internal.Gcflags) {
		fmt.Fprintf(h, "gone dump %d\n", time.Now().UnixNano())
	}
	return state
}

// goneStateSums describes the content of the state files of p, or their
// absence.
func goneStateSums(p *load.Package) string {
	var sums strings.Builder
	for _, name := range goneStateFiles {
		data, err := os.ReadFile(filepath.Join(p.Dir, name))
		if err != nil {
			continue
		}
		fmt.Fprintf(&sums, "gone %s %x\n", name, sha256.Sum256(data))
	}
	return sums.String()
}

// goneOutputID returns the build ID for the output of a, which is newID
// unless a compiled a package and its state files changed since its action ID
// was computed (D116). Such an output must not be found by that action ID: if
// the old files come back (git checkout, a deleted file), a hit would leave
// them so, next to a package compiled with other versions. So the output gets
// an action ID that no build computes, in the cache, in the package and in
// the binary linked from it. The content ID, all that other packages depend
// on, stays.
func goneOutputID(a *Action, newID string) string {
	if a.Mode != "build" || a.Package == nil {
		return newID
	}
	for _, dep := range a.Deps {
		if dep.Mode == "build check cache" && dep.Package == a.Package && dep.goneState != goneStateSums(a.Package) {
			a.actionID = cache.Subkey(a.actionID, "gone state rewritten")
			return buildid.HashToString(a.actionID) + buildIDSeparator + contentID(newID)
		}
	}
	return newID
}

// goneDumpFlags are the compiler flags that write GONE dumps.
var goneDumpFlags = []string{"gone-dump-gen", "gone-dump-schema", "gone-materialize"}

// goneDumps reports whether gcflags ask the compiler for a GONE dump.
func goneDumps(gcflags []string) bool {
	for _, f := range gcflags {
		name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		for _, d := range goneDumpFlags {
			if name == d {
				return true
			}
		}
	}
	return false
}

// goneCompileArgs returns the compiler arguments GONE adds for p: the
// package source directory, where the ECS generator keeps its state files.
// The compiler cannot take it from the file names: cgo and -overlay hand it
// copies in the work directory (DF14).
//
// Only packages of the main modules (or, in GOPATH mode, outside vendor/)
// may have their state files written; for any other package the compiler
// reads them but never writes (-gone-state-readonly): the module cache and
// vendor/ are not the user's to change, go mod verify would fail, and on
// a read-only module cache the write would fail silently.
func goneCompileArgs(p *load.Package) []any {
	if p.Dir == "" {
		return nil
	}
	args := []any{"-gone-pkgdir", p.Dir}
	if !goneStateWritable(p) {
		args = append(args, "-gone-state-readonly")
	}
	return args
}

// goneStateWritable reports whether the compiler may rewrite the GONE state
// files in the source directory of p.
func goneStateWritable(p *load.Package) bool {
	if p.Standard || p.Goroot {
		return false
	}
	if p.Module != nil {
		if !p.Module.Main {
			return false // a dependency, from the module cache or vendor/
		}
	} else if goneInVendor(p.Dir) {
		return false // GOPATH mode vendor/
	}
	if modcache := cfg.GOMODCACHE; modcache != "" && str.HasFilePathPrefix(p.Dir, modcache) {
		return false
	}
	return true
}

// goneInVendor reports whether dir is inside a vendor directory.
func goneInVendor(dir string) bool {
	for _, elem := range strings.Split(filepath.ToSlash(dir), "/") {
		if elem == "vendor" {
			return true
		}
	}
	return false
}

// goneSkipVet reports whether vet must skip p: vet type-checks the package
// from source with go/types, which does not read .gone files, so a package
// with GONE source would only produce spurious "undefined" errors. The
// package itself is still compiled; packages that import it are vetted
// against its export data as usual.
func goneSkipVet(p *load.Package) bool {
	return p != nil && len(p.GoneFiles) > 0
}
