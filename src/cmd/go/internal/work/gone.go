// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"cmd/go/internal/base"
	"cmd/go/internal/cache"
	"cmd/go/internal/cfg"
	"cmd/go/internal/fsys"
	"cmd/go/internal/gover"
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
	if dir, id := goneDebugDir(p); dir != "" {
		fmt.Fprintf(h, "gone debug source %s %s\n", dir, id)
	}
	for _, file := range p.GoFiles {
		if goneDebugVirtual(p, file) {
			fmt.Fprintf(h, "gone debug file %s\n", fsys.Actual(mkAbs(p.Dir, file)))
		}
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

// goneDebugged reports whether p is compiled for a debugger: without
// optimizations (-N), as dlv debug and dlv test do it, and with the real paths
// of the files (no -trimpath).
func goneDebugged(p *load.Package) bool {
	if cfg.BuildTrimpath {
		return false
	}
	debugged := false
	for _, f := range p.Internal.Gcflags {
		name, value, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if name == "N" {
			debugged = value != "false" && value != "0"
		}
	}
	return debugged
}

// goneDebugDir returns the directory for the generated code of p, which the
// compiler writes there for the debugger to show (-gone-debug-src, D153), and
// the id of the directory; "" if p is not to be debugged or has no such code.
func goneDebugDir(p *load.Package) (dir, id string) {
	if !goneDebugged(p) || p.Standard && len(p.GoneFiles) == 0 {
		return "", ""
	}
	return goneDebugRoot()
}

// goneDebugRoot is the directory gone-src in the build cache. Its id is part of
// the action ID of what is compiled with it: when the directory is deleted, the
// next one has another id, and the packages are compiled again and write their
// files. It is started anew once in goneDebugAge, since the files of code that
// is no more are never deleted one by one: a package from the build cache may
// still name them.
var goneDebugRoot = sync.OnceValues(func() (dir, id string) {
	root, _, err := cache.DefaultDir()
	if err != nil || root == "off" {
		return "", ""
	}
	return goneDebugStart(filepath.Join(root, "gone-src"), time.Now())
})

const goneDebugAge = 30 * 24 * time.Hour

func goneDebugStart(dir string, now time.Time) (string, string) {
	name := filepath.Join(dir, "id")
	if info, err := os.Stat(name); err == nil && now.Sub(info.ModTime()) > goneDebugAge {
		os.RemoveAll(dir)
	}
	if id, err := os.ReadFile(name); err == nil && len(id) > 0 {
		return dir, string(id)
	}
	id := fmt.Sprint(now.UnixNano())
	if os.MkdirAll(dir, 0o777) != nil || os.WriteFile(name, []byte(id), 0o666) != nil {
		return "", "" // a cache that cannot be written: debug without the files
	}
	return dir, id
}

// goneDebugVirtual reports whether the source file of p, which is in the overlay
// only, keeps the name of the file it is read from in the debug information:
// there is no file for a debugger to show under its name in the package. These
// are the query files and the generator output of the gone driver (D98).
func goneDebugVirtual(p *load.Package, file string) bool {
	return len(p.GoneFiles) > 0 && strings.HasSuffix(file, ".go") && goneDebugged(p) && goneVirtual(p, file)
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
	if dir, _ := goneDebugDir(p); dir != "" {
		args = append(args, "-gone-debug-src", dir)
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

// goneSkipFix reports whether the vet action a is to do nothing: its package
// has .gone files and fixes are asked for (go fix, go vet -fix). They would be
// edits of the Go files of goneVetFiles, not of the source.
func goneSkipFix(a *Action) bool {
	p := a.Package
	if len(p.GoneFiles) == 0 || cfg.CmdName != "fix" && !slices.Contains(VetFlags, "-fix") {
		return false
	}
	if !a.VetxOnly {
		fmt.Fprintf(os.Stderr, "go: no fixes for %s: it has .gone files\n", p.ImportPath)
	}
	return true
}

// goneVetFiles adds to the files of vcfg, the vet config of a, what the .gone
// files of the package are for go/types, which reads plain Go only (D147).
//
// The compiler writes them (-gone-materialize), with the declarations it
// generates and the positions of the source. That is quick: it stops before
// the type check. A .go file that the compiler generates declarations for is
// replaced as well; the others, with their comments, stay what vet reads.
func (b *Builder) goneVetFiles(a *Action, vcfg *vetConfig) error {
	p := a.Package
	if len(p.GoneFiles) == 0 {
		return nil
	}
	sh := b.Shell(a)

	var icfg bytes.Buffer
	icfg.WriteString("# import config\n")
	for _, raw := range slices.Sorted(maps.Keys(vcfg.ImportMap)) {
		if final := vcfg.ImportMap[raw]; final != raw {
			fmt.Fprintf(&icfg, "importmap %s=%s\n", raw, final)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(vcfg.PackageFile)) {
		fmt.Fprintf(&icfg, "packagefile %s=%s\n", path, vcfg.PackageFile[path])
	}
	importcfg := a.Objdir + "vet.importcfg"
	if err := sh.writeFile(importcfg, icfg.Bytes()); err != nil {
		return err
	}

	files := slices.Concat(vcfg.GoFiles, actualFiles(mkAbsFiles(p.Dir, p.GoneFiles)))
	const view = "view" // names the directory, whatever package this is
	dir := a.Objdir + "vet.gone"
	args := []any{
		cfg.BuildToolexec, base.Tool("compile"), "-o", a.Objdir + "vet.gone.a",
		"-p", pkgPath(a), "-lang=go" + gover.Lang(strings.TrimPrefix(vcfg.GoVersion, "go")),
		"-importcfg", importcfg,
		"-gone-materialize", dir, "-gone-pkgpath", view, "-gone-marks",
	}
	if p.Standard {
		args = append(args, "-std")
	}
	args = append(args, goneCompileArgs(p)...)
	out, err := sh.runOut(base.Cwd(), cfgChangedEnv, append(args, files)...)
	if err := sh.reportCmd("", "", out, err); err != nil {
		return err
	}
	if cfg.BuildN {
		return nil
	}

	dir = filepath.Join(dir, objabi.GonePathName(view))
	data, err := os.ReadFile(filepath.Join(dir, "materialize.json"))
	if err != nil {
		return err
	}
	var m struct { // cmd/compile/internal/gone.MaterializedManifest
		Files []struct{ Output, Generated string }
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("materialize.json of %s: %v", p.ImportPath, err)
	}
	if len(m.Files) != len(files) {
		return fmt.Errorf("materialize.json of %s has %d files, not %d", p.ImportPath, len(m.Files), len(files))
	}
	for i, f := range m.Files {
		if i >= len(vcfg.GoFiles) || f.Generated != "" {
			files[i] = filepath.Join(dir, f.Output)
		}
	}
	vcfg.GoFiles = files
	return nil
}

// goneVirtual reports whether the source file of p with the given name is in
// the overlay only, not on disk, as are the query files and the generator
// output of the gone driver (D148). It is not covered: cover reads the disk, and
// a profile that names such a file is of no use to go tool cover.
func goneVirtual(p *load.Package, file string) bool {
	name := mkAbs(p.Dir, file)
	if !fsys.Replaced(name) {
		return false
	}
	_, err := os.Stat(name)
	return err != nil
}

// goneCoverFiles adds the .gone files of p to the files cover instruments, and
// returns the names of the results. They are .gone files as well: the compiler
// generates for them what it does for the sources. A file that is in the overlay
// only is not covered, and is compiled as it is.
func goneCoverFiles(p *load.Package, objdir string, infiles, outfiles *[]string) []string {
	out := make([]string, len(p.GoneFiles))
	for i, file := range p.GoneFiles {
		if goneVirtual(p, file) {
			out[i] = file
			continue
		}
		out[i] = objdir + strings.TrimSuffix(file, ".gone") + ".cover.gone"
		*infiles = append(*infiles, mkAbs(p.Dir, file))
		*outfiles = append(*outfiles, out[i])
	}
	return out
}
