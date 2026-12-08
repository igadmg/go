// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"cmd/internal/objabi"
	"cmd/internal/quoted"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// materializedManifest is the driver's copy of the compiler's
// materialize.json. The compiler's type is in cmd/compile/internal/gone; the
// JSON is the contract between them.
type materializedManifest struct {
	Format  int                `json:"format"`
	Package string             `json:"package"`
	Files   []materializedFile `json:"files"`
}

type materializedFile struct {
	Source string `json:"source"`
	Output string `json:"output"`
}

// materializedPackage is one package the compiler wrote for external tools.
type materializedPackage struct {
	pkg      *listPackage
	dir      string
	manifest materializedManifest
}

// overlay is the JSON understood by go build and go/packages. Virtual paths
// do not exist on disk; both the go command and packages.Config.Overlay are
// given the same map.
type overlay struct {
	Replace map[string]string `json:"Replace"`
	// Gone maps an absolute .gone source to the virtual .go path that
	// represents it in Replace. The SDK uses it to parse materialized .gone
	// files without asking the go command to compile a second copy.
	Gone map[string]string `json:"Gone"`
}

// materialize writes every package with .gone files that patterns match to
// the cache and builds the overlay that maps its virtual .go files to the
// materialized ones. Imports are not materialized: a generator reads them
// from export data.
//
// The materialize build may fail in the final type check (user code can
// already refer to a symbol an external generator has not produced yet). That
// is not an error here: the compiler writes the artifact before the type
// check. A missing manifest is an error.
func (d *driver) materialize(patterns []string) ([]*materializedPackage, string, error) {
	d.collectCache()
	pkgs, err := d.roundPackages(patterns)
	if err != nil {
		return nil, "", err
	}

	var own []*listPackage
	for _, p := range pkgs {
		if !p.DepOnly {
			own = append(own, p)
		}
	}
	// One generate run materializes round by round (generationRounds): each
	// set of patterns has its own cache entry.
	key := hashBytes([]byte(strings.Join(patterns, "\n")))[:16]

	matRoot := filepath.Join(d.cache, "mat")
	objRoot := filepath.Join(d.cache, "obj")
	if err := os.MkdirAll(objRoot, 0o777); err != nil {
		return nil, "", err
	}

	// Materialization is a dump build, so the go command never caches it.
	// Cache it here instead: if no source file that can affect the generated
	// package changed, reuse the previous artifacts and overlay.
	exports, err := d.depExports(own)
	if err != nil {
		return nil, "", err
	}
	hash, err := d.sourceHash(pkgs, exports)
	if err != nil {
		return nil, "", err
	}
	// The generated files of pkgs, blanked: read once for the overlays of
	// this run.
	blanked, err := d.blankGenerated(pkgs)
	if err != nil {
		return nil, "", err
	}
	hashName := filepath.Join(d.cache, "materialize-"+key+".hash")
	overlayName := filepath.Join(d.cache, "overlay-"+key+".json")
	if old, err := os.ReadFile(hashName); err == nil && strings.TrimSpace(string(old)) == hash {
		if mat, err := d.reuseMaterialized(own); err == nil {
			// A used entry is fresh for collectCache.
			now := time.Now()
			os.Chtimes(hashName, now, now)
			if err := d.writeOverlay(overlayName, mat, blanked); err != nil {
				return nil, "", err
			}
			return mat, overlayName, nil
		}
		// A missing artifact falls through to a rebuild; materializePackage
		// replaces each package's artifacts.
	}

	var mat []*materializedPackage
	var todo []*listPackage
	for _, p := range own {
		if len(p.GoneFiles) == 0 {
			continue
		}
		if len(p.CgoFiles) > 0 {
			return nil, "", fmt.Errorf("%s: cgo and .gone in one package are not supported by gone generate", p.ImportPath)
		}
		todo = append(todo, p)
	}

	// A package that already refers to a symbol from a generator cannot be
	// type-checked before that generator has run, but the compiler writes
	// the materialized artifact before the type check. Materialize in
	// passes: a package unblocks its importers once its manifest exists.
	// A real syntax error makes no progress and is reported after the last
	// pass.
	blank, err := d.blankOverlay(blanked)
	if err != nil {
		return nil, "", err
	}
	done := make(map[string]bool, len(todo))
	errs := make(map[string]error, len(todo))
	for pass := 0; pass <= len(todo); pass++ {
		progress := false
		for _, p := range todo {
			if done[p.ImportPath] {
				continue
			}
			m, err := d.materializePackage(p, matRoot, objRoot, blank)
			if err != nil {
				errs[p.ImportPath] = err
				continue
			}
			delete(errs, p.ImportPath)
			done[p.ImportPath] = true
			progress = true
			mat = append(mat, &materializedPackage{
				pkg:      p,
				dir:      filepath.Join(matRoot, sanitize(p.ImportPath)),
				manifest: m,
			})
		}
		if len(done) == len(todo) {
			break
		}
		if !progress {
			break
		}
	}
	if len(done) != len(todo) {
		for _, p := range todo {
			if !done[p.ImportPath] {
				return nil, "", errs[p.ImportPath]
			}
		}
	}

	if err := d.writeOverlay(overlayName, mat, blanked); err != nil {
		return nil, "", err
	}
	if err := writeAtomic(hashName, []byte(hash+"\n")); err != nil {
		return nil, "", err
	}
	return mat, overlayName, nil
}

// writeOverlay writes the overlay of the materialized packages (buildOverlay).
func (d *driver) writeOverlay(name string, mat []*materializedPackage, blanked map[string]string) error {
	ov, err := d.buildOverlay(mat, blanked)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(ov, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(name, append(data, '\n'))
}

// materializePackage builds one package with -gone-materialize and reads
// its manifest. A type-check error after the artifact was written is fine:
// the compiler writes materialize.json before the full check.
//
// The build sees the generated files as they are: a package may use what a
// generator made. When that fails, it is tried again with the generated
// files blanked (blank, an overlay), as the generators see them: a stale
// generated file of a dependency must not block its own regeneration.
func (d *driver) materializePackage(p *listPackage, matRoot, objRoot, blank string) (materializedManifest, error) {
	dst := filepath.Join(matRoot, sanitize(p.ImportPath))
	manifestName := filepath.Join(dst, "materialize.json")
	gcflags, err := materializeGcflags(p.ImportPath, matRoot)
	if err != nil {
		return materializedManifest{}, err
	}
	build := func(overlay string) (string, error) {
		if err := os.RemoveAll(dst); err != nil {
			return "", err
		}
		args := []string{"build"}
		if overlay != "" {
			args = append(args, "-overlay="+overlay)
		}
		args = append(args,
			"-o", filepath.Join(objRoot, sanitize(p.ImportPath)+".a"),
			"-gcflags="+gcflags,
			p.ImportPath,
		)
		cmd := d.command(args...)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		return out.String(), err
	}
	out, runErr := build("")
	data, err := os.ReadFile(manifestName)
	if err != nil && blank != "" {
		// Report the first failure if this one fails too: it is the
		// build of the tree as it is.
		build(blank)
		data, err = os.ReadFile(manifestName)
	}
	if err != nil {
		if runErr != nil {
			return materializedManifest{}, fmt.Errorf("materializing %s: %v\n%s", p.ImportPath, runErr, strings.TrimSpace(out))
		}
		return materializedManifest{}, fmt.Errorf("materializing %s: %v", p.ImportPath, err)
	}
	return parseManifest(manifestName, data)
}

// parseManifest decodes the materialize.json data read from name.
func parseManifest(name string, data []byte) (materializedManifest, error) {
	var m materializedManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return materializedManifest{}, fmt.Errorf("%s: %v", name, err)
	}
	if m.Format != 2 {
		return materializedManifest{}, fmt.Errorf("%s: unsupported materialize format %d", name, m.Format)
	}
	return m, nil
}

// materializeGcflags returns the -gcflags value that materializes the
// package importPath into matRoot. The go command splits the flags after
// "pattern=" with cmd/internal/quoted, so they are joined with it: matRoot
// may contain spaces (a user cache directory).
func materializeGcflags(importPath, matRoot string) (string, error) {
	flags, err := quoted.Join([]string{
		"-gone-materialize=" + matRoot,
		"-gone-pkgpath=" + importPath,
	})
	if err != nil {
		return "", fmt.Errorf("materializing %s: %v", importPath, err)
	}
	return importPath + "=" + flags, nil
}

// reuseMaterialized rebuilds the in-memory package list and the overlay from
// a previous successful materialization. It fails if any manifest is missing.
func (d *driver) reuseMaterialized(pkgs []*listPackage) ([]*materializedPackage, error) {
	matRoot := filepath.Join(d.cache, "mat")
	var mat []*materializedPackage
	for _, p := range pkgs {
		if len(p.GoneFiles) == 0 {
			continue
		}
		dir := filepath.Join(matRoot, sanitize(p.ImportPath))
		name := filepath.Join(dir, "materialize.json")
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		m, err := parseManifest(name, data)
		if err != nil {
			return nil, err
		}
		mat = append(mat, &materializedPackage{pkg: p, dir: dir, manifest: m})
	}
	return mat, nil
}

// depExports returns "importPath exportFile" for every dependency of the
// packages with .gone files among own (not for own packages themselves),
// sorted. Lowering reads the dependencies from their export data, so that
// is what the materialize cache must key on: the export files of the build
// cache are named by a hash of their content, so a dependency whose export
// data changed (a plain Go edit, the generated output of an earlier round,
// a new gog output) gets a new name. A dependency that does not build has no
// export file; it is listed with an empty one.
//
// It runs go list -export on the imports of those packages only: own
// packages may not compile yet (they can refer to what a generator has not
// produced), and the materialize build compiles them anyway.
func (d *driver) depExports(own []*listPackage) ([]string, error) {
	ownPaths := make(map[string]bool, len(own))
	for _, p := range own {
		ownPaths[p.ImportPath] = true
	}
	imports := map[string]bool{}
	for _, p := range own {
		if len(p.GoneFiles) == 0 {
			continue
		}
		for _, imp := range p.Imports {
			if imp != "C" && !ownPaths[imp] {
				imports[imp] = true
			}
		}
	}
	if len(imports) == 0 {
		return nil, nil
	}
	args := []string{"list", "-e", "-deps", "-export", "-f", "{{.ImportPath}} {{.Export}}"}
	args = append(args, slices.Sorted(maps.Keys(imports))...)
	out, err := d.goOutput(args...)
	if err != nil && len(bytes.TrimSpace(out)) == 0 {
		return nil, err
	}
	var lines []string
	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\r\n")
		path, _, _ := strings.Cut(line, " ")
		if line == "" || ownPaths[path] {
			continue
		}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines, nil
}

// sourceHash hashes every input that can change a materialized package: the
// selected source files, the ECS state files, the module files, and the
// export data of the dependencies (exports, see depExports).
func (d *driver) sourceHash(pkgs []*listPackage, exports []string) (string, error) {
	var names []string
	for _, p := range pkgs {
		if p.DepOnly && len(p.GoneFiles) == 0 {
			continue
		}
		for _, name := range p.GoFiles {
			name = filepath.Join(p.Dir, name)
			// Files written by an external generator are inputs of the next
			// build, not of materialization: they cannot add .gone
			// declarations, and hashing them would invalidate the cache
			// right after every successful generate run.
			if data, err := os.ReadFile(name); err == nil && strings.HasPrefix(string(data), generatedHeader) {
				continue
			}
			names = append(names, name)
		}
		for _, name := range p.GoneFiles {
			names = append(names, filepath.Join(p.Dir, name))
		}
		for _, name := range p.CgoFiles {
			names = append(names, filepath.Join(p.Dir, name))
		}
		for _, name := range objabi.GoneStateFiles() {
			name = filepath.Join(p.Dir, name)
			if fileExists(name) {
				names = append(names, name)
			}
		}
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		name = filepath.Join(d.root, name)
		if fileExists(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	h := sha256.New()
	fmt.Fprintf(h, "toolchain=%s\n", d.toolchainID())
	fmt.Fprintf(h, "tags=%s\n", d.tags)
	for _, key := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOWORK"} {
		fmt.Fprintf(h, "%s=%s\n", key, os.Getenv(key))
	}
	// The GOFLAGS the go commands of the driver get, including those of the
	// go env config file.
	fmt.Fprintf(h, "GOFLAGS=%s\n", d.goflags())
	for _, name := range names {
		sum, err := hashFile(name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%s\n", name, sum)
	}
	for _, e := range exports {
		fmt.Fprintf(h, "export %s\n", e)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// cacheMaxAge is how long a round entry of the cache (materialize-<key>.hash,
// overlay-<key>.json) lives without a run that uses it (D12). A key is the
// hash of a round's patterns, so every distinct command line adds one.
const cacheMaxAge = 7 * 24 * time.Hour

// collectCache removes, once per run, the round entries of the cache that no
// run used for cacheMaxAge. An entry in use is rewritten or touched by every
// run that uses it; gone clean still removes everything.
func (d *driver) collectCache() {
	if d.cacheCollected || d.cache == "" {
		return
	}
	d.cacheCollected = true
	entries, err := os.ReadDir(d.cache)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		round := strings.HasPrefix(name, "materialize-") && strings.HasSuffix(name, ".hash") ||
			strings.HasPrefix(name, "overlay-") && strings.HasSuffix(name, ".json")
		if !round || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < cacheMaxAge {
			continue
		}
		os.Remove(filepath.Join(d.cache, name))
	}
}

// toolchainID identifies the compiler that materializes packages. A rebuilt
// compiler can lower the same sources differently, so it must invalidate the
// cache like a source change does. The compiler's -V=full line carries its
// content id (gone-content=..., buildID=... for devel builds), the same id
// cmd/go keys its build cache with (D13). Without it the size and mtime of
// the go command and the compiler stand in.
func (d *driver) toolchainID() string {
	if d.goCmd == "" {
		return ""
	}
	if d.toolID != "" {
		return d.toolID
	}
	if out, err := d.goOutput("tool", "compile", "-V=full"); err == nil {
		if line := strings.TrimSpace(string(out)); strings.Contains(line, "gone-content=") || strings.Contains(line, "buildID=") {
			d.toolID = line
			return d.toolID
		}
	}
	names := []string{d.goCmd}
	if out, err := d.goOutput("env", "GOTOOLDIR"); err == nil {
		names = append(names, filepath.Join(strings.TrimSpace(string(out)), "compile"+exeSuffix()))
	}
	var b strings.Builder
	for _, name := range names {
		fi, err := os.Stat(name)
		if err != nil {
			fmt.Fprintf(&b, "%s:missing;", name)
			continue
		}
		fmt.Fprintf(&b, "%s:%d:%d;", name, fi.Size(), fi.ModTime().UnixNano())
	}
	d.toolID = b.String()
	return d.toolID
}

// buildOverlay maps a virtual .go path in each package directory to the
// materialized file. The virtual path is what makes the go command and
// go/packages see the file at all; the .gone source stays in place and is
// ignored by stock tooling.
//
// External generators must never see their own previous output: it would
// either duplicate declarations or hide a type that the next run has to
// recompute. blanked (blankGenerated) replaces every generated file in the
// analysis view with an empty package clause. This covers materialized
// packages and plain .go packages that only carry annotations.
func (d *driver) buildOverlay(mat []*materializedPackage, blanked map[string]string) (*overlay, error) {
	ov := &overlay{Replace: maps.Clone(blanked), Gone: map[string]string{}}
	if ov.Replace == nil {
		ov.Replace = map[string]string{}
	}

	for _, mp := range mat {
		for i, f := range mp.manifest.Files {
			if !strings.HasSuffix(f.Source, ".gone") {
				continue
			}
			base := strings.TrimSuffix(f.Source, ".gone")
			name := "zz_gone_materialized_" + strconv.Itoa(i) + "_" + base + ".go"
			virtual := filepath.Join(mp.pkg.Dir, name)
			if _, err := os.Stat(virtual); err == nil {
				return nil, fmt.Errorf("%s already exists; remove it before running gone generate", virtual)
			}
			real := filepath.Join(mp.dir, f.Output)
			if _, err := os.Stat(real); err != nil {
				return nil, fmt.Errorf("materialized file %s: %v", real, err)
			}
			ov.Replace[virtual] = real
			ov.Gone[filepath.Join(mp.pkg.Dir, f.Source)] = virtual
		}
	}
	return ov, nil
}

// blankOverlay writes a go build overlay of blanked (blankGenerated) and
// returns its path; "" when it is empty.
func (d *driver) blankOverlay(blanked map[string]string) (string, error) {
	if len(blanked) == 0 {
		return "", nil
	}
	data, err := json.MarshalIndent(overlay{Replace: blanked}, "", "  ")
	if err != nil {
		return "", err
	}
	name := filepath.Join(d.cache, "blank-overlay.json")
	if err := writeAtomic(name, append(data, '\n')); err != nil {
		return "", err
	}
	return name, nil
}

// blankGenerated maps every generated file of pkgs to an empty package
// clause. GOROOT packages are left out: gone generate never writes there.
func (d *driver) blankGenerated(pkgs []*listPackage) (map[string]string, error) {
	replace := map[string]string{}
	emptyDir := filepath.Join(d.cache, "empty")
	for _, p := range pkgs {
		if p.Standard || p.Goroot {
			continue
		}
		for _, name := range p.GoFiles {
			real := filepath.Join(p.Dir, name)
			data, err := os.ReadFile(real)
			if err != nil || !strings.HasPrefix(string(data), generatedHeader) {
				continue
			}
			if err := os.MkdirAll(emptyDir, 0o777); err != nil {
				return nil, err
			}
			empty := filepath.Join(emptyDir, sanitize(p.ImportPath)+"_"+name)
			if err := writeAtomic(empty, []byte("package "+p.Name+"\n")); err != nil {
				return nil, err
			}
			replace[real] = empty
		}
	}
	return replace, nil
}

func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, name)
}
