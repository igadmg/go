// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"cmd/internal/objabi"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// This file holds what lets a run skip work whose inputs did not change
// (D95): the stamps of the tools the driver builds, the cache of generator
// output and the fast path of a build whose sources are all as the last
// build left them. Each one compares the size and mtime of files and the
// entries of directories, as make does, instead of hashing contents or
// asking the go command: on a large module the go command's own check costs
// more than the work it saves.

// fileStamp is the size and mtime of a file; Size is -1 for a missing file.
type fileStamp struct {
	Size int64 `json:"size"`
	Mod  int64 `json:"mod"`
}

func statStamp(name string) fileStamp {
	fi, err := os.Stat(name)
	if err != nil {
		return fileStamp{Size: -1}
	}
	return fileStamp{Size: fi.Size(), Mod: fi.ModTime().UnixNano()}
}

// dirEntryStamp is one entry of a directory: a file with its stamp or a
// subdirectory by name.
type dirEntryStamp struct {
	Name string
	Dir  bool
	fileStamp
}

// readDirStamps returns the entries of dir; nil when dir cannot be read.
func readDirStamps(dir string) []dirEntryStamp {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]dirEntryStamp, 0, len(entries))
	for _, e := range entries {
		s := dirEntryStamp{Name: e.Name(), Dir: e.IsDir()}
		if !s.Dir {
			if info, err := e.Info(); err == nil {
				s.fileStamp = fileStamp{Size: info.Size(), Mod: info.ModTime().UnixNano()}
			} else {
				s.Size = -1
			}
		}
		out = append(out, s)
	}
	return out
}

// sourceExts are the extensions of the files go/build takes into a package.
var sourceExts = map[string]bool{
	".go": true, ".gone": true, ".c": true, ".cc": true, ".cpp": true, ".cxx": true,
	".m": true, ".h": true, ".hh": true, ".hpp": true, ".hxx": true,
	".f": true, ".F": true, ".for": true, ".f90": true,
	".s": true, ".S": true, ".sx": true, ".swig": true, ".swigcxx": true, ".syso": true,
}

// isSourceEntry reports an entry of a package directory that generation can
// depend on beside the compiler's state files: a source, a go.mod (it ends
// the module) or a directory a ... pattern can match. Anything else is not
// an input: the program that go build puts there, a profile, a data file.
func isSourceEntry(e dirEntryStamp) bool {
	if e.Dir {
		return !ignoredDirName(e.Name)
	}
	return sourceExts[filepath.Ext(e.Name)] || e.Name == "go.mod"
}

// isInputEntry is isSourceEntry with the state files, which the compiler
// writes and reads.
func isInputEntry(e dirEntryStamp) bool {
	return isSourceEntry(e) || !e.Dir && slices.Contains(objabi.GoneStateFiles(), e.Name)
}

// ignoredDirName reports a directory name that the go command skips in a
// ... pattern.
func ignoredDirName(name string) bool {
	return name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// hashDirStamps hashes the entries of dir as readDirStamps returned them,
// those that keep takes (nil: all), without the files in skip (keyed by
// normPath). A new file, a removed one, an edited one and a new
// subdirectory all change the hash; the files of a subdirectory do not.
func hashDirStamps(dir string, entries []dirEntryStamp, skip map[string]bool, keep func(dirEntryStamp) bool) string {
	if entries == nil {
		return "unreadable"
	}
	h := sha256.New()
	for _, e := range entries {
		if keep != nil && !keep(e) {
			continue
		}
		if e.Dir {
			fmt.Fprintf(h, "d %s\n", e.Name)
			continue
		}
		if skip[normPath(filepath.Join(dir, e.Name))] {
			continue
		}
		fmt.Fprintf(h, "f %s %d %d\n", e.Name, e.Size, e.Mod)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// readDirsStamps reads the entries of dirs in parallel.
func readDirsStamps(dirs []string) map[string][]dirEntryStamp {
	out := make(map[string][]dirEntryStamp, len(dirs))
	var mu sync.Mutex
	work := make(chan string)
	var wg sync.WaitGroup
	for range min(materializeJobs(), max(len(dirs), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for dir := range work {
				entries := readDirStamps(dir)
				mu.Lock()
				out[dir] = entries
				mu.Unlock()
			}
		}()
	}
	for _, dir := range dirs {
		work <- dir
	}
	close(work)
	wg.Wait()
	return out
}

// stampsFresh reports whether every directory of want hashes as recorded,
// given the entries got of now, without the files of skip and those that
// keep leaves out.
func stampsFresh(want map[string]string, got map[string][]dirEntryStamp, skip map[string]bool, keep func(dirEntryStamp) bool) bool {
	for dir := range want {
		if hashDirStamps(dir, got[dir], skip, keep) != want[dir] {
			return false
		}
	}
	return true
}

func filesFresh(want map[string]fileStamp) bool {
	for name, st := range want {
		if statStamp(name) != st {
			return false
		}
	}
	return true
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// relevantEnv returns the variables of env that can change what the go
// command builds or what a generator writes, sorted: GO*, CGO_*, GONE_*
// (but GONE_LIST, which the driver sets per run) and the C toolchain.
func relevantEnv(env []string) string {
	var keep []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case k == listEnv:
		case strings.HasPrefix(k, "GO"), strings.HasPrefix(k, "CGO_"),
			k == "CC", k == "CXX", k == "AR", k == "PKG_CONFIG":
			keep = append(keep, kv)
		}
	}
	sort.Strings(keep)
	return strings.Join(keep, "\n")
}

// buildEnv is relevantEnv of env with the variables that go env -w set, for
// the keys of what depends on the environment of a go command.
func (d *driver) buildEnv(env []string) string {
	return relevantEnv(env) + "\n" + d.goenvFiles()
}

// targetEnv are the variables that say how to build for one target, beside
// GOOS and GOARCH: they do not fit another one.
var targetEnv = []string{
	"GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
	"AR", "CC", "CXX", "FC", "PKG_CONFIG", "PKG_CONFIG_PATH", "PKG_CONFIG_LIBDIR", "PKG_CONFIG_SYSROOT_DIR",
}

// hostEnv is the environment to build a tool in that the driver runs: d.env()
// with the host as the target. In a cross build the variables that are meant
// for the target only are left out, CGO_* too (D156). The host is always
// named, so that a tool has the same key in a cross build and in a native one,
// and go env -w GOOS is not used for it.
func (d *driver) hostEnv() []string {
	goos, goarch := d.goenv("GOHOSTOS"), d.goenv("GOHOSTARCH")
	if goos == "" || goarch == "" { // go env failed, go build says why
		goos, goarch = runtime.GOOS, runtime.GOARCH
	}
	cross := d.goenv("GOOS") != goos || d.goenv("GOARCH") != goarch
	env := slices.DeleteFunc(d.env(), func(kv string) bool {
		k, v, _ := strings.Cut(kv, "=")
		if !slices.Contains(targetEnv, k) && !strings.HasPrefix(k, "CGO_") {
			return false
		}
		return cross || v == "" // empty is as not set
	})
	return setEnv(setEnv(env, "GOOS", goos), "GOARCH", goarch)
}

// goenvFiles returns the contents of the files the go command takes its
// variables from when the environment has none: that of go env -w and
// GOROOT/go.env (R65).
func (d *driver) goenvFiles() string {
	if d.goenvData == nil {
		data := ""
		names := []string{filepath.Join(d.goenv("GOROOT"), "go.env")}
		if name := d.goenv("GOENV"); name != "" && name != "off" {
			names = append(names, name)
		}
		for _, name := range names {
			if b, err := os.ReadFile(name); err == nil {
				data += name + "\n" + string(b) + "\n"
			}
		}
		d.goenvData = &data
	}
	return *d.goenvData
}

// goCmdPath returns the go command as a file name, for its stamp.
func (d *driver) goCmdPath() string {
	if filepath.IsAbs(d.goCmd) {
		return d.goCmd
	}
	if path, err := exec.LookPath(d.goCmd); err == nil {
		return path
	}
	return d.goCmd
}

// toolStamp records what a tool binary of the cache was built from: the
// directories of the packages it links, the go.mod, go.sum and go.work
// files of its build, the go command and the compiler's directory.
type toolStamp struct {
	Key   string               `json:"key"`
	Bin   fileStamp            `json:"bin"`
	Files map[string]fileStamp `json:"files"`
	Dirs  map[string]string    `json:"dirs"`
}

func readToolStamp(bin string) (*toolStamp, error) {
	data, err := os.ReadFile(bin + ".stamp")
	if err != nil {
		return nil, err
	}
	var st toolStamp
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// toolFresh reports whether bin is what a go build of its sources would
// make now: its stamp has key, bin is the file the build wrote, and none of
// the files it was built from changed.
func toolFresh(bin, key string) bool {
	st, err := readToolStamp(bin)
	if err != nil || st.Key != key || statStamp(bin) != st.Bin {
		return false
	}
	return filesFresh(st.Files) && stampsFresh(st.Dirs, readDirsStamps(slices.Collect(mapKeys(st.Dirs))), nil, nil)
}

// buildTool builds pkg into bin with go build in dir, unless the stamp of
// bin says it is fresh (D95). Before the build it lists what pkg links and
// stamps it: a file edited during the build leaves the stamp older than
// the binary, and the next run builds again.
func (d *driver) buildTool(bin, key, dir string, env []string, pkg string) error {
	if toolFresh(bin, key) {
		return nil
	}
	os.Remove(bin + ".stamp")
	st := d.toolInputs(key, dir, env, pkg)
	cmd := exec.Command(d.goCmd, "build", "-o", bin, pkg)
	cmd.Dir = dir
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	if st == nil {
		return nil
	}
	st.Bin = statStamp(bin)
	if data, err := json.Marshal(st); err == nil {
		writeFile(bin+".stamp", data)
	}
	return nil
}

// toolInputs stamps what pkg is built from; nil when it cannot be listed
// (go build reports the error).
func (d *driver) toolInputs(key, dir string, env []string, pkg string) *toolStamp {
	cmd := exec.Command(d.goCmd, "list", "-deps", "-f", "{{.Dir}}|{{with .Module}}{{.GoMod}}{{end}}", pkg)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	st := &toolStamp{Key: key, Files: map[string]fileStamp{}, Dirs: map[string]string{}}
	var dirs []string
	addFile := func(name string) {
		if name != "" && name != os.DevNull {
			st.Files[name] = statStamp(name)
		}
	}
	for line := range strings.Lines(string(out)) {
		pdir, gomod, _ := strings.Cut(strings.TrimSpace(line), "|")
		if pdir != "" {
			dirs = append(dirs, pdir)
		}
		if gomod != "" {
			addFile(gomod)
			addFile(filepath.Join(filepath.Dir(gomod), "go.sum"))
		}
	}
	cmd = exec.Command(d.goCmd, "env", "GOWORK")
	cmd.Dir = dir
	cmd.Env = env
	if out, err := cmd.Output(); err == nil {
		if work := strings.TrimSpace(string(out)); work != "" && work != "off" {
			addFile(work)
			addFile(work + ".sum")
		}
	}
	addFile(d.goCmdPath())
	if tooldir := d.goenv("GOTOOLDIR"); tooldir != "" {
		dirs = append(dirs, tooldir)
	}
	got := readDirsStamps(dirs)
	for _, pdir := range dirs {
		st.Dirs[pdir] = hashDirStamps(pdir, got[pdir], nil, nil)
	}
	return st
}

// sumCache hashes file contents, once per file stamp.
type sumCache struct {
	m map[string]sumEntry
}

type sumEntry struct {
	st  fileStamp
	sum string
}

func (c *sumCache) sum(name string) string {
	st := statStamp(name)
	if st.Size < 0 {
		return "missing"
	}
	if e, ok := c.m[name]; ok && e.st == st {
		return e.sum
	}
	sum, err := hashFile(name)
	if err != nil {
		return "unreadable"
	}
	if c.m == nil {
		c.m = map[string]sumEntry{}
	}
	c.m[name] = sumEntry{st, sum}
	return sum
}

// generatorKey hashes the inputs of one generator run (D95): the
// generator binary, its arguments and environment, the package list it
// reads (GONE_LIST), the overlay with the files it maps to, and the .go and
// .gone files of the packages of the round that the overlay does not
// replace. A generator's output is a function of these: the SDK reads the
// target packages from their files and the overlay, and everything else
// from export data, whose files the list names by content.
func (d *driver) generatorKey(g GeneratorConfig, bin, overlayPath, listSum string, round generationRound) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "gone generator output 1\n")
	fmt.Fprintf(h, "generator=%s bin=%s %v\n", g.Name, bin, statStamp(bin))
	fmt.Fprintf(h, "cwd=%s\npatterns=%s\ngo=%s\n", d.cwd, strings.Join(round.patterns, ","), d.goCmd)
	fmt.Fprintf(h, "env=%s\n", d.buildEnv(d.env()))
	fmt.Fprintf(h, "list=%s\n", listSum)

	data, err := os.ReadFile(overlayPath)
	if err != nil {
		return "", err
	}
	var ov overlay
	if err := json.Unmarshal(data, &ov); err != nil {
		return "", err
	}
	fmt.Fprintf(h, "overlay=%s\n", hashBytes(data))
	replaced := make(map[string]bool, len(ov.Replace))
	for _, virtual := range slices.Sorted(mapKeys(ov.Replace)) {
		replaced[normPath(virtual)] = true
		if real := ov.Replace[virtual]; real != "" {
			fmt.Fprintf(h, "replace %s %s\n", virtual, d.sums.sum(real))
		}
	}
	for _, path := range slices.Sorted(mapKeys(round.pkgs)) {
		dir := round.pkgs[path].Dir
		fmt.Fprintf(h, "package %s %s\n", path, dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".gone") {
				continue
			}
			full := filepath.Join(dir, name)
			if replaced[normPath(full)] {
				continue
			}
			fmt.Fprintf(h, "file %s %s\n", name, d.sums.sum(full))
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// runGeneratorCached runs one generator of a round, or takes its output
// from the cache when a run with the same inputs (generatorKey) made it.
func (d *driver) runGeneratorCached(g GeneratorConfig, bin, overlayPath string, round generationRound) ([]outputFile, error) {
	list, err := d.generatorList(round.patterns)
	if err != nil {
		return nil, fmt.Errorf("generator %q: %v", g.Name, err)
	}
	key, err := d.generatorKey(g, bin, overlayPath, d.genListSum, round)
	if err != nil {
		return d.runGenerator(g, bin, overlayPath, list, round.patterns, "")
	}
	name := filepath.Join(d.cache, "gen", key[:32]+".json")
	if data, err := os.ReadFile(name); err == nil {
		var out output
		if err := json.Unmarshal(data, &out); err == nil {
			now := time.Now()
			os.Chtimes(name, now, now)
			return out.Files, nil
		}
	}
	return d.runGenerator(g, bin, overlayPath, list, round.patterns, name)
}

// fastState is what a build records for the next one to skip generation
// (D95): the run's key, the hashes of the inputs (isInputEntry) in the
// directories of every package it listed (without the generated files of
// the run, which Files stamps), the hashes of everything in the directories
// its tools were built from, the files it depends on beside them and its
// query overlay.
type fastState struct {
	Key          string               `json:"key"`
	Dirs         map[string]string    `json:"dirs"`
	ToolDirs     map[string]string    `json:"toolDirs"`
	Skip         []string             `json:"skip"`
	Files        map[string]fileStamp `json:"files"`
	QueryOverlay string               `json:"queryOverlay"`
}

func (d *driver) fastName(patterns []string) string {
	what := d.cwd + "\n" + strings.Join(patterns, "\n")
	if d.testDeps {
		what = "test\n" + what // go test needs more packages (R55)
	}
	return filepath.Join(d.cache, "fast-"+hashBytes([]byte(what))[:16]+".json")
}

// fastKey hashes what a build depends on beside files: the patterns, the
// directory, the flags and the environment of the go commands, and the
// configuration of generators.
func (d *driver) fastKey(patterns []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "gone fast path 2\ncwd=%s\nroot=%s\npatterns=%s\n", d.cwd, d.root, strings.Join(patterns, "\n"))
	fmt.Fprintf(h, "goflags=%s\nenv=%s\ngo=%s\n", d.goflags(), d.buildEnv(d.env()), d.goCmd)
	cfg, _ := json.Marshal(d.cfg)
	fmt.Fprintf(h, "config=%s\n", cfg)
	return hex.EncodeToString(h.Sum(nil))
}

// fastWalkRoots returns the directories to walk, and reports whether the fast path can tell for patterns that no
// package was added: a pattern without ... names its packages, which the
// list of the last build has, and a directory pattern with ... is walked
// from them. An import path pattern with ... is not.
func (d *driver) fastWalkRoots(patterns []string) ([]string, bool) {
	var roots []string
	for _, p := range patterns {
		if !strings.Contains(p, "...") {
			continue
		}
		prefix, _, _ := strings.Cut(p, "...")
		if !(strings.HasPrefix(p, ".") || filepath.IsAbs(p)) || !strings.HasSuffix(prefix, "/") && prefix != "" {
			return nil, false
		}
		root := prefix
		if !filepath.IsAbs(root) {
			root = filepath.Join(d.cwd, root)
		}
		roots = append(roots, filepath.Clean(root))
	}
	return roots, true
}

// walkDirs returns root and the directories below it that a ... pattern
// can match: as the go command, it skips testdata and names that start
// with . or _.
func walkDirs(root string) []string {
	var dirs []string
	filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return nil
		}
		if path != root && ignoredDirName(e.Name()) {
			return filepath.SkipDir
		}
		dirs = append(dirs, path)
		return nil
	})
	return dirs
}

// fastPath reports whether the last build of patterns left everything as
// it is now: then generation would write nothing, and the build goes
// straight to the final go command with the query overlay of that build.
func (d *driver) fastPath(patterns []string) bool {
	if hasOverlayFlag([]string{"GOFLAGS=" + d.goflags()}) {
		return false
	}
	data, err := os.ReadFile(d.fastName(patterns))
	if err != nil {
		return false
	}
	var st fastState
	if err := json.Unmarshal(data, &st); err != nil || st.Key != d.fastKey(patterns) {
		return false
	}
	skip := make(map[string]bool, len(st.Skip))
	for _, name := range st.Skip {
		skip[name] = true
	}
	if !filesFresh(st.Files) {
		return false
	}
	// A directory of a tool may be one of a package too: read it once.
	all := maps.Clone(st.Dirs)
	maps.Copy(all, st.ToolDirs)
	got := readDirsStamps(slices.Collect(mapKeys(all)))
	if !stampsFresh(st.Dirs, got, skip, isInputEntry) || !stampsFresh(st.ToolDirs, got, nil, nil) {
		return false
	}
	d.queryOverlay = st.QueryOverlay
	return true
}

// fastBefore reads, before generation lists anything, the directories the
// last build of patterns recorded. saveFast compares them with what it
// reads at the end: a file edited while the run worked may not be in what
// it generated, and must not be in what the next run trusts.
func (d *driver) fastBefore(patterns []string) map[string][]dirEntryStamp {
	data, err := os.ReadFile(d.fastName(patterns))
	if err != nil {
		return nil
	}
	var st fastState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil
	}
	return readDirsStamps(slices.Collect(mapKeys(st.Dirs)))
}

// saveFast records the build that generate just made, a run that began at
// started, for fastPath. It records nothing when a source may have been
// edited after the run read it: then the next build must not trust what
// this one generated. For a directory of before the entries tell; for
// another one (the first build of patterns has none in before) the mtimes
// of its files do (R53).
func (d *driver) saveFast(patterns []string, before map[string][]dirEntryStamp, started time.Time) {
	name := d.fastName(patterns)
	os.Remove(name)
	saving := time.Now()
	edited := func(st fileStamp) bool {
		return st.Mod >= started.UnixNano() && st.Mod <= saving.UnixNano()
	}
	roots, ok := d.fastWalkRoots(patterns)
	if !ok || d.fastDirs == nil || hasOverlayFlag([]string{"GOFLAGS=" + d.goflags()}) {
		return
	}
	dirSet := map[string]bool{}
	for _, dir := range d.fastDirs {
		dirSet[dir] = true
	}
	for _, root := range roots {
		for _, dir := range walkDirs(root) {
			dirSet[dir] = true
		}
	}

	st := &fastState{Key: d.fastKey(patterns), Dirs: map[string]string{}, ToolDirs: map[string]string{}, Files: map[string]fileStamp{}, QueryOverlay: d.queryOverlay}
	skip := map[string]bool{}
	for _, gen := range d.fastGenerated {
		skip[normPath(gen)] = true
		st.Skip = append(st.Skip, normPath(gen))
		st.Files[gen] = statStamp(gen)
	}
	sort.Strings(st.Skip)

	// The tools: a generator built from other sources writes other files.
	for _, bin := range d.toolBins {
		ts, err := readToolStamp(bin)
		if err != nil {
			return
		}
		st.Files[bin] = ts.Bin
		maps.Copy(st.Files, ts.Files)
		maps.Copy(st.ToolDirs, ts.Dirs)
	}
	inputs := []string{filepath.Join(d.root, configFile), d.goCmdPath()}
	if gomod := d.goenv("GOMOD"); gomod != "" && gomod != os.DevNull {
		inputs = append(inputs, gomod, filepath.Join(filepath.Dir(gomod), "go.sum"))
	}
	if work := d.goenv("GOWORK"); work != "" && work != "off" {
		inputs = append(inputs, work, work+".sum")
	}
	for _, f := range inputs {
		stamp := statStamp(f)
		if edited(stamp) {
			return
		}
		st.Files[f] = stamp
	}
	if exe, err := os.Executable(); err == nil {
		st.Files[exe] = statStamp(exe)
	}
	if tooldir := d.goenv("GOTOOLDIR"); tooldir != "" && st.ToolDirs[tooldir] == "" {
		st.ToolDirs[tooldir] = hashDirStamps(tooldir, readDirStamps(tooldir), nil, nil)
	}
	if d.queryOverlay != "" {
		data, err := os.ReadFile(d.queryOverlay)
		if err != nil {
			return
		}
		var ov overlay
		if err := json.Unmarshal(data, &ov); err != nil {
			return
		}
		st.Files[d.queryOverlay] = statStamp(d.queryOverlay)
		for _, real := range ov.Replace {
			st.Files[real] = statStamp(real)
		}
	}

	dirs := slices.Collect(mapKeys(dirSet))
	now := readDirsStamps(dirs)
	for _, dir := range dirs {
		// The state files are not compared: the run itself writes them.
		if old, ok := before[dir]; ok {
			if hashDirStamps(dir, old, skip, isSourceEntry) != hashDirStamps(dir, now[dir], skip, isSourceEntry) {
				return
			}
		} else {
			for _, e := range now[dir] {
				if !e.Dir && isSourceEntry(e) && !skip[normPath(filepath.Join(dir, e.Name))] && edited(e.fileStamp) {
					return
				}
			}
		}
		st.Dirs[dir] = hashDirStamps(dir, now[dir], skip, isInputEntry)
	}
	data, err := json.Marshal(st)
	if err != nil {
		return
	}
	writeFile(name, data)
}

// goenv returns a variable of go env. The variables the driver needs come
// from one go env call per run.
func (d *driver) goenv(name string) string {
	if d.goEnv == nil {
		d.goEnv = map[string]string{}
		if d.goCmd == "" {
			return ""
		}
		cmd := exec.Command(d.goCmd, "env", "-json", "GOENV", "GOMOD", "GOFLAGS", "GOROOT", "GOTOOLDIR", "GOWORK",
			"GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH")
		cmd.Dir = d.cwd
		cmd.Env = baseEnv()
		if out, err := cmd.Output(); err == nil {
			json.Unmarshal(out, &d.goEnv)
		}
	}
	return d.goEnv[name]
}
