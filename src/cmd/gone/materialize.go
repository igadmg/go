// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"cmd/internal/objabi"
	"cmd/internal/quoted"
	"cmd/internal/robustio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// materializedManifest is the driver's copy of the compiler's
// materialize.json. The compiler's type is in cmd/compile/internal/gone; the
// JSON is the contract between them.
//
// Every struct and constant that the driver shares with the compiler or the
// SDK is copied, since they are in different modules: gone/doc/14 §5 is the
// specification, protocol_test.go compares the copies.
type materializedManifest struct {
	Format  int                `json:"format"`
	Package string             `json:"package"`
	Files   []materializedFile `json:"files"`
}

// materializedFormat is the only format of materialize.json the driver reads.
const materializedFormat = 2

type materializedFile struct {
	Source string `json:"source"`
	Output string `json:"output"`
	// Generated is, for a plain .go source a generator added declarations
	// to, the file of those declarations alone (relative to the package
	// directory, slash-separated).
	Generated string `json:"generated,omitempty"`
}

// generatedPartPrefix starts the virtual file that adds to a package the
// declarations generated for the types of its plain .go source
// zz_gone_generated_<base>.go.
const generatedPartPrefix = "zz_gone_generated_"

// materializedPackage is one package the compiler wrote for external tools.
type materializedPackage struct {
	pkg      *listPackage
	dir      string
	manifest materializedManifest

	// key is the name of its cache entry, and generated the generatedSum
	// that the text was made with.
	key       string
	generated string
}

// overlay is the overlay file of the driver: Replace is that of go build
// -overlay, the other fields are the driver's own. The generators and the
// editor read the sources of the packages through it; the go commands get
// only the part in Build. Virtual paths do not exist on disk.
type overlay struct {
	Replace map[string]string `json:"Replace"`
	// Gone maps an absolute .gone source to the virtual .go path that
	// represents it in Replace. The SDK uses it to parse materialized .gone
	// files without asking the go command to compile a second copy.
	Gone map[string]string `json:"Gone"`
	// Build is the part of Replace that the go commands of the driver get
	// too (D98): the query files and the generator output kept in the
	// cache. A generator that lists packages itself passes it to go list,
	// so that its dependencies are built as the driver builds them; the
	// rest of Replace (materialized .gone files, blanked generated files)
	// is only for reading sources.
	Build map[string]string `json:"Build,omitempty"`
}

// materialize writes every package with .gone files that patterns match to
// the cache and builds the overlay that maps its virtual .go files to the
// materialized ones. Imports are not materialized: a generator reads them
// from export data.
//
// The materialize build always fails: the compiler stops as soon as the view
// is written (D93), before the type check, and leaves no object file. That is
// not an error here, and user code that already refers to a symbol an
// external generator has not produced yet is materialized just the same. A
// missing manifest is an error.
//
// Materialization is a dump build, so the go command never caches it (DF14).
// The driver caches it per package instead: a package is materialized into
// mat/<key>/, where key hashes every input that can change its view
// (packageKeys). An entry is reused whenever its key comes back, so editing
// one package of a round rebuilds that package only, and undoing an edit
// finds the old entry. The packages that do need a build are built in
// parallel (materializePackages).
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
	// The overlay of a round is rewritten by every run that has the round;
	// it is named by the round's patterns.
	roundKey := hashBytes([]byte(strings.Join(patterns, "\n")))[:16]
	overlayName := filepath.Join(d.cache, "overlay-"+roundKey+".json")

	matRoot := filepath.Join(d.cache, "mat")
	objRoot := filepath.Join(d.cache, "obj")
	if err := os.MkdirAll(objRoot, 0o777); err != nil {
		return nil, "", err
	}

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

	exports, err := d.depExports(own)
	if err != nil {
		return nil, "", err
	}
	keys, err := d.packageKeys(pkgs, todo, exports)
	if err != nil {
		return nil, "", err
	}
	// The generated files of pkgs, blanked: read once for the overlays of
	// this run.
	blanked, err := d.blankGenerated(pkgs)
	if err != nil {
		return nil, "", err
	}

	done := make(map[string]*materializedPackage, len(todo))
	var build []*listPackage
	for _, p := range todo {
		root := filepath.Join(matRoot, keys[p.ImportPath])
		if mp, err := reuseMaterialized(p, root); err == nil {
			// A used entry is fresh for collectCache.
			now := time.Now()
			os.Chtimes(root, now, now)
			mp.key = keys[p.ImportPath]
			done[p.ImportPath] = mp
			continue
		}
		// A missing or broken entry is rebuilt; materializePackage
		// replaces the package's artifacts.
		build = append(build, p)
	}
	if len(build) > 0 {
		built, err := d.materializePackages(pkgs, build, keys, matRoot, objRoot, blanked)
		if err != nil {
			return nil, "", err
		}
		maps.Copy(done, built)
	}

	mat := make([]*materializedPackage, 0, len(todo))
	for _, p := range todo {
		mat = append(mat, done[p.ImportPath])
	}
	if err := d.writeOverlay(overlayName, mat, blanked); err != nil {
		return nil, "", err
	}
	return mat, overlayName, nil
}

// materializePackages materializes the packages of build, each into
// matRoot/<its key>, in parallel. A package starts once the packages of
// build that it imports, directly or not, are done: its materialize build
// compiles them, and it may use what they declare.
//
// The compiler writes the view before the type check (D93), so a package
// that refers to what a generator has not produced yet still materializes.
// A package that failed (its build compiles what it imports) is
// tried again after the others, in passes, while a pass makes progress. A
// real syntax error makes no progress and is reported after the last pass.
func (d *driver) materializePackages(pkgs, build []*listPackage, keys map[string]string, matRoot, objRoot string, blanked map[string]string) (map[string]*materializedPackage, error) {
	byPath := make(map[string]*listPackage, len(pkgs))
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	inBuild := make(map[string]bool, len(build))
	for _, p := range build {
		inBuild[p.ImportPath] = true
	}

	one := func(p *listPackage) (*materializedPackage, error) {
		return d.materializeInto(p, matRoot, keys[p.ImportPath], objRoot, blanked)
	}

	// The go commands of the goroutines read the driver's GOFLAGS, which
	// is read lazily: read it here, before they start.
	d.goflags()

	type result struct {
		mp  *materializedPackage
		err error
	}
	results := make([]result, len(build))
	finished := make(map[string]chan struct{}, len(build))
	for _, p := range build {
		finished[p.ImportPath] = make(chan struct{})
	}
	sem := make(chan struct{}, materializeJobs())
	var wg sync.WaitGroup
	for i, p := range build {
		var deps []string
		for dep := range importClosure(byPath, p.ImportPath) {
			if inBuild[dep] {
				deps = append(deps, dep)
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(finished[p.ImportPath])
			// The import graph has no cycles: every wait ends.
			for _, dep := range deps {
				<-finished[dep]
			}
			sem <- struct{}{}
			mp, err := one(p)
			<-sem
			results[i] = result{mp, err}
		}()
	}
	wg.Wait()

	for pass := 0; pass < len(build); pass++ {
		failed, progress := false, false
		for i, p := range build {
			if results[i].err == nil {
				continue
			}
			failed = true
			mp, err := one(p)
			results[i] = result{mp, err}
			if err == nil {
				progress = true
			}
		}
		if !failed || !progress {
			break
		}
	}

	out := make(map[string]*materializedPackage, len(build))
	for i, p := range build {
		if results[i].err != nil {
			return nil, results[i].err
		}
		out[p.ImportPath] = results[i].mp
	}
	return out, nil
}

// materializeInto materializes p into the entry key of matRoot and records
// there the generated files it was made with.
func (d *driver) materializeInto(p *listPackage, matRoot, key, objRoot string, blanked map[string]string) (*materializedPackage, error) {
	root := filepath.Join(matRoot, key)
	sum := d.generatedSum(p.Dir)
	m, usedBlank, err := d.materializePackage(p, root, objRoot, blanked)
	if err != nil {
		return nil, err
	}
	if usedBlank {
		sum = blankedSum
	}
	if err := writeFile(filepath.Join(root, generatedSumFile), []byte(sum)); err != nil {
		return nil, err
	}
	return &materializedPackage{pkg: p, dir: filepath.Join(root, objabi.GonePathName(p.ImportPath)), manifest: m, key: key, generated: sum}, nil
}

const (
	// generatedSumFile is the file of a materialize entry with the
	// generatedSum of its package when the text was made.
	generatedSumFile = "generated.sum"

	// blankedSum stands there for a text made without the generated files
	// of the package (blankOverlay). It is no generatedSum.
	blankedSum = "blanked"
)

// generatedSum hashes the names and contents of what the external generators
// wrote for the package in dir, in the tree or in the cache; "" for nothing.
func (d *driver) generatedSum(dir string) string {
	dir = filepath.Clean(dir)
	files := map[string]string{}
	add := func(name, real string) {
		if data, err := os.ReadFile(real); err == nil && strings.HasPrefix(string(data), generatedHeader) {
			files[name] = hashBytes(data)
		}
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
				add(e.Name(), filepath.Join(dir, e.Name()))
			}
		}
	}
	for virtual, real := range d.outFiles {
		if filepath.Dir(virtual) == dir {
			add(filepath.Base(virtual), real)
		}
	}
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&b, "%s\x00%s\n", name, files[name])
	}
	return hashBytes([]byte(b.String()))
}

// editorText returns the packages of the run whose text was made with other
// generated files than they have now, materialized with these (D155).
//
// The text of a round is made for the generators, before they write. But
// what the compiler generates for a type depends on the types it is made of,
// and a generator may declare one of them: a struct with a field of such a
// type gets EcsRemapIds only when the compiler sees refs in it. The generators
// keep the text of the round, or their output would be an input of theirs;
// the editor gets this one.
//
// A package that does not materialize now keeps the text of the round: the
// build reports what is wrong with it.
func (d *driver) editorText() []*materializedPackage {
	matRoot := filepath.Join(d.cache, "mat")
	objRoot := filepath.Join(d.cache, "obj")
	fresh := make([]*materializedPackage, len(d.runMat))
	d.goflags() // read before the goroutines start, as in materializePackages
	sem := make(chan struct{}, materializeJobs())
	var wg sync.WaitGroup
	for i, mp := range d.runMat {
		sum := d.generatedSum(mp.pkg.Dir)
		if sum == mp.generated {
			continue
		}
		key := hashBytes([]byte(mp.key + "\n" + sum))[:32]
		root := filepath.Join(matRoot, key)
		if kept, err := reuseMaterialized(mp.pkg, root); err == nil {
			now := time.Now()
			os.Chtimes(root, now, now)
			fresh[i] = kept
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// Its imports are compiled: a later round, or this one, built
			// them with their generated files.
			if made, err := d.materializeInto(mp.pkg, matRoot, key, objRoot, nil); err == nil {
				fresh[i] = made
			}
		}()
	}
	wg.Wait()
	return slices.DeleteFunc(fresh, func(mp *materializedPackage) bool { return mp == nil })
}

// materializeJobs is how many materialize builds run at once.
func materializeJobs() int {
	return max(1, runtime.GOMAXPROCS(0))
}

// importClosure returns the packages of byPath that path imports, directly
// or not, without path itself.
func importClosure(byPath map[string]*listPackage, path string) map[string]bool {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(path string) {
		p := byPath[path]
		if p == nil {
			return
		}
		for _, imp := range p.Imports {
			if !seen[imp] {
				seen[imp] = true
				walk(imp)
			}
		}
	}
	walk(path)
	delete(seen, path)
	return seen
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
	if err := writeFile(name, append(data, '\n')); err != nil {
		return err
	}
	// A used overlay is fresh for collectCache.
	now := time.Now()
	return os.Chtimes(name, now, now)
}

// materializePackage builds one package with -gone-materialize and reads
// its manifest. The build fails once the view is written (the compiler stops
// there, D93): the manifest, not the exit status, says whether it worked.
//
// The build sees the generated files as they are: a package may use what a
// generator made. When that fails, it is tried again with the generated files
// of p blanked (blankOverlay), as the generators see them: a stale one must not
// block its own regeneration. Those of its imports stay: an earlier round made
// them, and the code of the imports may need them (D140). usedBlank reports
// that the text is of the second try.
func (d *driver) materializePackage(p *listPackage, matRoot, objRoot string, blanked map[string]string) (m materializedManifest, usedBlank bool, err error) {
	dst := filepath.Join(matRoot, objabi.GonePathName(p.ImportPath))
	manifestName := filepath.Join(dst, "materialize.json")
	gcflags, err := materializeGcflags(p.ImportPath, matRoot)
	if err != nil {
		return materializedManifest{}, false, err
	}
	build := func(overlay string) (string, error) {
		if err := robustio.RemoveAll(dst); err != nil {
			return "", err
		}
		args := []string{"build"}
		if overlay != "" {
			args = append(args, "-overlay="+overlay)
		}
		args = append(args,
			"-o", filepath.Join(objRoot, objabi.GonePathName(p.ImportPath)+".a"),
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
	out, runErr := build(d.runOverlay)
	data, err := os.ReadFile(manifestName)
	if err != nil {
		blank, blankErr := d.blankOverlay(p, blanked)
		if blankErr != nil {
			return materializedManifest{}, false, blankErr
		}
		if blank != "" {
			// Report the first failure if this one fails too: it is
			// the build of the tree as it is.
			build(blank)
			usedBlank = true
			data, err = os.ReadFile(manifestName)
		}
	}
	if err != nil {
		if runErr != nil {
			return materializedManifest{}, false, fmt.Errorf("materializing %s: %v\n%s", p.ImportPath, runErr, strings.TrimSpace(out))
		}
		return materializedManifest{}, false, fmt.Errorf("materializing %s: %v", p.ImportPath, err)
	}
	m, err = parseManifest(manifestName, data)
	return m, usedBlank, err
}

// parseManifest decodes the materialize.json data read from name.
func parseManifest(name string, data []byte) (materializedManifest, error) {
	var m materializedManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return materializedManifest{}, fmt.Errorf("%s: %v", name, err)
	}
	if m.Format != materializedFormat {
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

// reuseMaterialized returns the package p materialized under root by an
// earlier run. It fails if the manifest or a file it names is missing.
func reuseMaterialized(p *listPackage, root string) (*materializedPackage, error) {
	dir := filepath.Join(root, objabi.GonePathName(p.ImportPath))
	name := filepath.Join(dir, "materialize.json")
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	m, err := parseManifest(name, data)
	if err != nil {
		return nil, err
	}
	for _, f := range m.Files {
		if _, err := os.Stat(filepath.Join(dir, f.Output)); err != nil {
			return nil, err
		}
		if f.Generated != "" {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Generated))); err != nil {
				return nil, err
			}
		}
	}
	sum, err := os.ReadFile(filepath.Join(root, generatedSumFile))
	if err != nil {
		return nil, err
	}
	return &materializedPackage{pkg: p, dir: dir, manifest: m, generated: string(sum)}, nil
}

// depExports returns "importPath contentID" for every dependency of own that
// is not in own, sorted; nil if no package of own has .gone files. Lowering
// reads the dependencies from their export data, so that is what the
// materialize cache must key on.
//
// The content ID is the second half of the build ID: the hash of the export
// data without the build ID, the same ID cmd/go keys the compile of an
// importer with. An edit that leaves the export data as it was (a comment, a
// function body) keeps it, so it does not rebuild the materialization of
// every importer. The name of the export file would: it is the hash of the
// whole file, build ID included. A dependency that does not build has no
// build ID; it is listed with an empty one.
//
// The imports of every package of own are listed, not only those of the
// .gone packages: a .gone package that imports a plain package of own sees
// the export data of that package, which depends on its imports.
//
// It runs go list -export on those imports only: own packages may not
// compile yet (they can refer to what a generator has not produced), and the
// materialize build compiles them anyway.
func (d *driver) depExports(own []*listPackage) ([]string, error) {
	ownPaths := make(map[string]bool, len(own))
	gone := false
	for _, p := range own {
		ownPaths[p.ImportPath] = true
		gone = gone || len(p.GoneFiles) > 0
	}
	if !gone {
		return nil, nil
	}
	imports := map[string]bool{}
	for _, p := range own {
		for _, imp := range p.Imports {
			if imp != "C" && !ownPaths[imp] {
				imports[imp] = true
			}
		}
	}
	if len(imports) == 0 {
		return nil, nil
	}
	if lines, ok := d.depExportsFromRun(ownPaths, imports); ok {
		return lines, nil
	}
	args := append([]string{"list", "-e", "-deps", "-export", "-f", "{{.ImportPath}} {{.BuildID}}"}, d.genOverlayArgs()...)
	args = append(args, slices.Sorted(maps.Keys(imports))...)
	out, err := d.goOutput(args...)
	if err != nil && len(bytes.TrimSpace(out)) == 0 {
		return nil, err
	}
	var lines []string
	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\r\n")
		path, buildID, _ := strings.Cut(line, " ")
		if line == "" || ownPaths[path] {
			continue
		}
		lines = append(lines, path+" "+contentID(buildID))
	}
	sort.Strings(lines)
	return lines, nil
}

// depExportsFromRun is depExports taken from the run's list (D92): imports
// and what they import, directly or not, without the packages of ownPaths.
// It reports false when the run's list cannot stand in: it was not made
// with -export, a generated file changed since (runListStale), or it lacks
// a package.
func (d *driver) depExportsFromRun(ownPaths, imports map[string]bool) ([]string, bool) {
	if len(d.runList) == 0 || d.runListStale || d.runList[0].raw == nil {
		return nil, false
	}
	byPath := make(map[string]*listPackage, len(d.runList))
	for _, p := range d.runList {
		byPath[p.ImportPath] = p
	}
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(path string) bool {
		if seen[path] {
			return true
		}
		seen[path] = true
		p := byPath[path]
		if p == nil {
			return false
		}
		for _, imp := range p.Imports {
			if imp != "C" && !walk(imp) {
				return false
			}
		}
		return true
	}
	for imp := range imports {
		if !walk(imp) {
			return nil, false
		}
	}
	var lines []string
	for path := range seen {
		if !ownPaths[path] {
			lines = append(lines, path+" "+contentID(byPath[path].BuildID))
		}
	}
	sort.Strings(lines)
	return lines, true
}

// contentID returns the content ID of a build ID: its last element
// (actionID/contentID, or longer for a binary; cmd/go/internal/work).
func contentID(buildID string) string {
	return buildID[strings.LastIndex(buildID, "/")+1:]
}

// packageKeys returns the materialize cache key of every package of todo. A
// key hashes every input that can change the package's materialized view:
//
//   - the toolchain, the build tags and environment, GOFLAGS, go.mod and
//     go.sum;
//   - the source files and ECS state files of the package, and of every
//     package it imports, directly or not, that is in the round (pkgs that
//     are not DepOnly);
//   - the export data of every package it imports, directly or not, that is
//     not in the round (exports, see depExports). A dependency with .gone
//     files that does not build (it may refer to what a generator has not
//     produced yet) has no export data: its source and state files stand
//     in. A dependency that builds is keyed by its export data only, so an
//     edit to it that keeps its API does not rebuild its importers.
//
// Files written by an external generator are not in it: the text is what the
// generators read, and hashing them would invalidate the cache right after
// every successful generate run. The text of the editor does depend on them
// (editorText).
// Packages of the round that the package does not import are not inputs:
// an edit to one of them leaves its key as it was.
func (d *driver) packageKeys(pkgs, todo []*listPackage, exports []string) (map[string]string, error) {
	byPath := make(map[string]*listPackage, len(pkgs))
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	exportIDs := make(map[string]string, len(exports))
	for _, e := range exports {
		path, id, _ := strings.Cut(e, " ")
		exportIDs[path] = id
	}

	header := sha256.New()
	fmt.Fprintf(header, "toolchain=%s\n", d.toolchainID())
	fmt.Fprintf(header, "tags=%s\n", d.tags)
	for _, key := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOWORK"} {
		fmt.Fprintf(header, "%s=%s\n", key, os.Getenv(key))
	}
	fmt.Fprintf(header, "goenv=%s\n", d.goenvFiles())
	// The GOFLAGS the go commands of the driver get, including those of the
	// go env config file.
	fmt.Fprintf(header, "GOFLAGS=%s\n", d.goflags())
	for _, name := range []string{"go.mod", "go.sum"} {
		name = filepath.Join(d.root, name)
		if !fileExists(name) {
			continue
		}
		sum, err := hashFile(name)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(header, "%s\x00%s\n", name, sum)
	}
	headerSum := header.Sum(nil)

	// The packages of a round share most of their imports: hash each
	// package's files once.
	inputs := map[string]string{}
	packageInputs := func(p *listPackage) (string, error) {
		if s, ok := inputs[p.ImportPath]; ok {
			return s, nil
		}
		var names []string
		for _, name := range p.GoFiles {
			names = append(names, filepath.Join(p.Dir, name))
		}
		for _, name := range p.GoneFiles {
			names = append(names, filepath.Join(p.Dir, name))
		}
		for _, name := range p.CgoFiles {
			names = append(names, filepath.Join(p.Dir, name))
		}
		for _, name := range objabi.GoneStateFiles() {
			if name = filepath.Join(p.Dir, name); fileExists(name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		var b strings.Builder
		for _, name := range names {
			data, err := os.ReadFile(d.genFile(name))
			if err != nil {
				return "", err
			}
			if strings.HasSuffix(name, ".go") && strings.HasPrefix(string(data), generatedHeader) {
				continue
			}
			fmt.Fprintf(&b, "%s\x00%s\n", name, hashBytes(data))
		}
		inputs[p.ImportPath] = b.String()
		return inputs[p.ImportPath], nil
	}

	keys := make(map[string]string, len(todo))
	for _, p := range todo {
		h := sha256.New()
		h.Write(headerSum)
		fmt.Fprintf(h, "package %s\n", p.ImportPath)
		s, err := packageInputs(p)
		if err != nil {
			return nil, err
		}
		h.Write([]byte(s))
		for _, path := range slices.Sorted(maps.Keys(importClosure(byPath, p.ImportPath))) {
			q := byPath[path]
			if q == nil {
				continue
			}
			id, built := exportIDs[path]
			if !q.DepOnly || len(q.GoneFiles) > 0 && id == "" {
				s, err := packageInputs(q)
				if err != nil {
					return nil, err
				}
				fmt.Fprintf(h, "source %s\n%s", path, s)
			}
			if built {
				fmt.Fprintf(h, "export %s %s\n", path, id)
			}
		}
		keys[p.ImportPath] = hex.EncodeToString(h.Sum(nil))[:32]
	}
	return keys, nil
}

// cacheMaxAge is how long an entry of the cache lives without a run that
// uses it (D12): a round's overlay-<key>.json, a package's mat/<key>/. Every
// distinct command line adds a round entry, every distinct state of a
// package a mat entry.
const cacheMaxAge = 7 * 24 * time.Hour

// collectCache removes, once per run, the entries of the cache that no run
// used for cacheMaxAge. An entry in use is rewritten or touched by every run
// that uses it; gone clean still removes everything. materialize-<key>.hash
// files are the round entries of older drivers.
func (d *driver) collectCache() {
	if d.cacheCollected || d.cache == "" {
		return
	}
	d.cacheCollected = true
	stale := func(e os.DirEntry) bool {
		info, err := e.Info()
		return err == nil && time.Since(info.ModTime()) >= cacheMaxAge
	}
	if entries, err := os.ReadDir(d.cache); err == nil {
		for _, e := range entries {
			name := e.Name()
			round := strings.HasPrefix(name, "materialize-") && strings.HasSuffix(name, ".hash") ||
				strings.HasPrefix(name, "overlay-") && strings.HasSuffix(name, ".json") ||
				strings.HasPrefix(name, "blank-overlay-") && strings.HasSuffix(name, ".json") ||
				strings.HasPrefix(name, "fast-") && strings.HasSuffix(name, ".json")
			if round && !e.IsDir() && stale(e) {
				os.Remove(filepath.Join(d.cache, name))
			}
		}
	}
	matRoot := filepath.Join(d.cache, "mat")
	if entries, err := os.ReadDir(matRoot); err == nil {
		inUse := d.manifestEntries(matRoot)
		for _, e := range entries {
			if e.IsDir() && stale(e) && !inUse[normPath(e.Name())] {
				os.RemoveAll(filepath.Join(matRoot, e.Name()))
			}
		}
	}
	// The generator outputs (D95): a hit touches its entry.
	genRoot := filepath.Join(d.cache, "gen")
	if entries, err := os.ReadDir(genRoot); err == nil {
		for _, e := range entries {
			if !e.IsDir() && stale(e) {
				os.Remove(filepath.Join(genRoot, e.Name()))
			}
		}
	}
}

// manifestEntries returns the names (normPath) of the entries of matRoot
// that the editor manifest maps files to. It covers every package of the
// module that a run ever materialized, and the editor reads the files of a
// package nobody built for a week too (R59).
func (d *driver) manifestEntries(matRoot string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(d.root, ".gone", "overlay.json"))
	if err != nil {
		return nil
	}
	var ov overlay
	if err := json.Unmarshal(data, &ov); err != nil {
		return nil
	}
	prefix := normPath(matRoot) + string(filepath.Separator)
	inUse := map[string]bool{}
	for _, real := range ov.Replace {
		if rel, ok := strings.CutPrefix(normPath(real), prefix); ok {
			key, _, _ := strings.Cut(rel, string(filepath.Separator))
			inUse[key] = true
		}
	}
	return inUse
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
	// The -V=full line of a compiler is kept by its stamp and the go
	// command's (D95): asking a compiler costs a go command per run.
	var names []string
	names = append(names, d.goCmdPath())
	if tooldir := d.goenv("GOTOOLDIR"); tooldir != "" {
		names = append(names, filepath.Join(tooldir, "compile"+exeSuffix()))
	}
	var stamp strings.Builder
	for _, name := range names {
		fmt.Fprintf(&stamp, "%s %v\n", name, statStamp(name))
	}
	idFile := filepath.Join(d.cache, "toolid")
	if data, err := os.ReadFile(idFile); err == nil {
		if st, line, ok := strings.Cut(string(data), "\x00"); ok && st == stamp.String() {
			d.toolID = line
			return d.toolID
		}
	}
	if out, err := d.goOutput("tool", "compile", "-V=full"); err == nil {
		if line := strings.TrimSpace(string(out)); strings.Contains(line, "gone-content=") || strings.Contains(line, "buildID=") {
			d.toolID = line
			writeFile(idFile, []byte(stamp.String()+"\x00"+line))
			return d.toolID
		}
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
// materialized file. The SDK reads the file under that path in place of the
// .gone source, which stays where it is; Gone leads from one to the other.
//
// External generators must never see their own previous output: it would
// either duplicate declarations or hide a type that the next run has to
// recompute. blanked (blankGenerated) replaces every generated file in the
// analysis view with an empty package clause. This covers materialized
// packages and plain .go packages that only carry annotations.
func (d *driver) buildOverlay(mat []*materializedPackage, blanked map[string]string) (*overlay, error) {
	// The query files of generate (D94) and the generator output in the
	// cache (D98), blanked as in the tree: the generators read the files of
	// a target package through the overlay, and go list counts them.
	ov := &overlay{Replace: d.withBuildFiles(blanked), Gone: map[string]string{}, Build: d.buildFiles()}

	for _, mp := range mat {
		for i, f := range mp.manifest.Files {
			if !strings.HasSuffix(f.Source, ".gone") {
				// A plain .go source is read from disk, not as its
				// materialized copy: what the generators declared for its
				// types (EcsRemapIds of a struct of a .go file) is a file
				// of its own. go list does not get this overlay, only the
				// editor reads it (writeIdeOverlay).
				if f.Generated == "" || !strings.HasSuffix(f.Source, ".go") {
					continue
				}
				virtual := filepath.Join(mp.pkg.Dir, generatedPartPrefix+f.Source)
				if _, err := os.Stat(virtual); err == nil {
					return nil, fmt.Errorf("%s already exists; remove it before running gone generate", virtual)
				}
				real := filepath.Join(mp.dir, filepath.FromSlash(f.Generated))
				if _, err := os.Stat(real); err != nil {
					return nil, fmt.Errorf("materialized file %s: %v", real, err)
				}
				ov.Replace[virtual] = real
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

// blankOverlay writes a go build overlay of the files of p in blanked
// (blankGenerated) and returns its path; "" when there are none.
func (d *driver) blankOverlay(p *listPackage, blanked map[string]string) (string, error) {
	own := make(map[string]string)
	for real, empty := range blanked {
		if filepath.Dir(real) == filepath.Clean(p.Dir) {
			own[real] = empty
		}
	}
	if len(own) == 0 {
		return "", nil
	}
	// With the query files of generate (D94) and the generator output in
	// the cache (D98): the blanked build must compile the imports as the
	// first one did.
	replace := d.withBuildFiles(own)
	data, err := json.MarshalIndent(overlay{Replace: replace}, "", "  ")
	if err != nil {
		return "", err
	}
	name := filepath.Join(d.cache, "blank-overlay-"+hashBytes([]byte(p.ImportPath))[:16]+".json")
	if err := writeFile(name, append(data, '\n')); err != nil {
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
			// Output in the cache (D98) is read where the overlay has it.
			data, err := os.ReadFile(d.genFile(real))
			if err != nil || !strings.HasPrefix(string(data), generatedHeader) {
				continue
			}
			dir := filepath.Join(emptyDir, objabi.GonePathName(p.ImportPath))
			if err := os.MkdirAll(dir, 0o777); err != nil {
				return nil, err
			}
			empty := filepath.Join(dir, name)
			if err := writeFile(empty, []byte("package "+p.Name+"\n")); err != nil {
				return nil, err
			}
			replace[real] = empty
		}
	}
	return replace, nil
}

// writeFile writes data to name unless name has it already: a file of the
// cache that several runs share keeps its mtime then, and the fast path of
// the other runs works on (R58). A reader never sees a part of the file.
func writeFile(name string, data []byte) error {
	if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".tmp*")
	if err != nil {
		return fmt.Errorf("writing %s: %v", name, err)
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err1 := tmp.Close(); err == nil {
		err = err1
	}
	if err == nil {
		// A program may have the old file open for a moment.
		err = robustio.Rename(tmp.Name(), name)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("writing %s: %v", name, err)
	}
	return nil
}
