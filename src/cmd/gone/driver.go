// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"cmd/internal/quoted"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
)

// driver is one invocation of the gone command.
type driver struct {
	// goCmd is the go command of this toolchain. Generators must be built and
	// run with it: a stock toolchain cannot parse .gone sources and has no
	// package ecs.
	goCmd string

	// cwd is where the user invoked gone. Package patterns are resolved
	// against it, and go build/test/run run there.
	cwd string

	// root is the main module directory: gone.ext lives there and generators
	// are discovered from its module graph.
	root string

	// cache holds materialized packages, built generators and the generated
	// file manifest. It is derived from GOCACHE unless GONE_CACHE is set.
	cache string

	// tags is the -tags value from the command line. It must reach go list,
	// materialization and the generator, not only the final go build.
	tags string

	// flags are the module flags of the command line (-mod, -modfile; see
	// forwardedFlags) as -name=value. Like tags, the go commands the driver
	// runs itself get them through GOFLAGS.
	flags []string

	// toolID identifies the go command and compiler; see toolchainID.
	toolID string

	// cacheCollected reports that this run removed the stale round entries
	// of the cache (collectCache).
	cacheCollected bool

	// runList is what generate listed for the whole run (go list -deps
	// -export): the rounds take their packages from it instead of listing
	// again (D3), and their export data and generator lists too (D92),
	// until a round writes or removes a generated file, which changes the
	// files of its package and the export data of its importers
	// (runListStale).
	runList      []*listPackage
	runPatterns  []string
	runListStale bool

	// testDeps asks generate for the packages that only the tests of the
	// patterns import (R55): go test.
	testDeps bool

	// ownOnly makes a package of another module among the patterns an error
	// (R61): gone generate. A build of one only generates nothing in it.
	ownOnly bool

	// queryWarnings is what the last run of querygen left out (R62).
	queryWarnings []string

	// changes counts the generated files this run wrote or removed.
	changes int

	// genList is the go list output the generators of a round share
	// (sdk.ListEnv): saved for genListPatterns when changes was
	// genListChanges, so a file a generator writes makes the next one list
	// again.
	genList         string
	genListPatterns []string
	genListChanges  int

	// queryOverlay adds the generated query files to the final go command.
	// It is empty when the query phase produced nothing.
	queryOverlay string

	// earlyQueries asks generate to make the query overlay before the
	// run's go list (D94): build, test and run, whose final go command gets
	// it, so that the final build finds the packages generate compiled.
	earlyQueries bool

	// genQueries reports that generate runs with a query overlay made
	// before its go list (D94): genOverlay is its file ("" when the query
	// phase produced nothing), genReplace its map keyed by normPath,
	// genMeta the fingerprint of the ECS meta files it was made from and
	// genDigest the digest of its files.
	genQueries bool
	genOverlay string
	genReplace map[string]string
	genFiles   map[string]string // genReplace with the keys as querygen wrote them
	genMeta    string
	genDigest  string

	// outFiles maps the package path of each generator output kept in the
	// cache ("output": "cache" in gone.ext, D98) to its file there, and
	// outNorm is outFiles keyed by normPath. runOverlay is the overlay of
	// the go commands of generate: the query files (genOverlay) and
	// outFiles; "" when there are none.
	outFiles   map[string]string
	outNorm    map[string]string
	runOverlay string

	// overlayPaths are the per-round materialization overlays. They are merged
	// into .gone/overlay.json for the editor, which reads one manifest.
	overlayPaths []string

	// runMat are the packages the rounds of the run materialized
	// (editorText).
	runMat []*materializedPackage

	// userFlags is the GOFLAGS the user set: the environment variable or, if
	// it is empty, the go env config file (go env -w). userFlagsOK reports
	// whether it was read; see userGOFLAGS.
	userFlags   string
	userFlagsOK bool

	cfg *Config

	// goEnv holds the go env variables of the run (goenv).
	goEnv map[string]string

	goenvData *string // goenvFiles

	// sums hashes file contents once per file stamp (generatorKey).
	sums sumCache

	// genListSum is the hash of the contents of genList.
	genListSum string

	// fastDirs are the directories of the packages generate listed, and
	// fastGenerated the generated files of its packages, before and after
	// the run; toolBins are the tools it built. saveFast records them
	// (D95).
	fastDirs      []string
	fastGenerated []string
	toolBins      []string
}

// siblingGo finds the go command of the toolchain this gone belongs to. An
// installed toolchain is a copy of the tree it was built in, so the go next
// to the gone executable comes first: runtime.GOROOT is the build tree (or
// nothing, in a -trimpath release build) and may hold another toolchain or
// none at all. It returns "" when neither has a go command.
func siblingGo() string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	if root := runtime.GOROOT(); root != "" {
		dirs = append(dirs, filepath.Join(root, "bin"))
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, "go"+exeSuffix())
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// goCommand returns the go command to run: driver.goCmd.
func goCommand() (string, error) {
	if name := os.Getenv("GONE_GO"); name != "" {
		return name, nil
	}
	if name := siblingGo(); name != "" {
		return name, nil
	}
	name, err := exec.LookPath("go")
	if err != nil {
		return "", fmt.Errorf("no go command: %v", err)
	}
	return name, nil
}

func newDriver() (*driver, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	d := &driver{
		cwd:   cwd,
		root:  os.Getenv("GONE_ROOT"),
		cache: os.Getenv("GONE_CACHE"),
	}
	if d.goCmd, err = goCommand(); err != nil {
		return nil, err
	}

	if d.root == "" {
		root, err := d.moduleRoot()
		if err != nil {
			return nil, err
		}
		d.root = root
	}
	if d.root == "" {
		d.root = cwd
	}

	if d.cache == "" {
		switch {
		case os.Getenv("GOCACHE") != "":
			d.cache = filepath.Join(os.Getenv("GOCACHE"), "gone")
		default:
			dir, err := os.UserCacheDir()
			if err != nil {
				d.cache = filepath.Join(d.root, ".gone-cache")
			} else {
				d.cache = filepath.Join(dir, "gone")
			}
		}
	}
	// One GOCACHE is shared by every module on the machine; materialized
	// packages, overlays and the generated-file manifest belong to one module
	// root. Keep them apart by a hash of that root.
	d.cache = filepath.Join(d.cache, hashBytes([]byte(d.root))[:16])
	if err := os.MkdirAll(d.cache, 0o777); err != nil {
		return nil, fmt.Errorf("creating cache: %v", err)
	}

	cfg, err := loadConfig(d.root)
	if err != nil {
		return nil, err
	}
	d.cfg = cfg
	return d, nil
}

// moduleRoot returns the directory of the main module, or "" outside a
// module.
func (d *driver) moduleRoot() (string, error) {
	gomod := d.goenv("GOMOD")
	if gomod == "" || gomod == os.DevNull || !fileExists(gomod) {
		return "", nil
	}
	return filepath.Dir(gomod), nil
}

func fileExists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

// env returns the environment of child go commands. GOTOOLCHAIN=local keeps a
// missing toolchain from being downloaded; the driver is part of the
// toolchain it drives.
func (d *driver) env() []string {
	env := baseEnv()
	if d.tags == "" && len(d.flags) == 0 {
		return env
	}
	return setEnv(env, "GOFLAGS", d.goflags())
}

// baseEnv is the environment of the driver plus GOTOOLCHAIN=local.
func baseEnv() []string {
	env := os.Environ()
	if os.Getenv("GOTOOLCHAIN") == "" {
		env = append(env, "GOTOOLCHAIN=local")
	}
	return env
}

// goflags returns the GOFLAGS of the driver's go commands: the user's GOFLAGS
// followed by -tags and the module flags of the command line.
//
// A non-empty GOFLAGS variable replaces the GOFLAGS of the go env config file
// as a whole: the go command reads the file only when the variable is empty.
// So the user's flags are taken as the go command would take them, from the
// variable or else from the file. Otherwise `go env -w GOFLAGS=-mod=vendor`
// would be lost as soon as the command line has -tags.
func (d *driver) goflags() string {
	v := d.userGOFLAGS()
	if d.tags != "" {
		v = appendFlag(v, "-tags="+d.tags)
	}
	for _, f := range d.flags {
		v = appendFlag(v, f)
	}
	return v
}

// userGOFLAGS returns the GOFLAGS the user set (see driver.userFlags). The
// go env config file is read by `go env GOFLAGS` with the driver's own
// environment, once.
func (d *driver) userGOFLAGS() string {
	if d.userFlagsOK {
		return d.userFlags
	}
	d.userFlagsOK = true
	d.userFlags = os.Getenv("GOFLAGS")
	if d.userFlags != "" || d.goCmd == "" {
		return d.userFlags
	}
	d.userFlags = d.goenv("GOFLAGS")
	return d.userFlags
}

// setFlags records the flags of a go build/test/run command line that the
// driver's own go commands need too. A relative -modfile is made absolute:
// the go command resolves it against its working directory, and the driver
// runs some go commands in the module root rather than in d.cwd.
//
// The flags go to the driver's go commands in GOFLAGS, which can quote a
// flag with one kind of quotes only: a flag with both is an error here
// rather than a flag the go command splits (R41).
func (d *driver) setFlags(args []string) error {
	d.tags = extractTags(args)
	d.flags = forwardedFlags(args)
	for i, f := range d.flags {
		if v, ok := strings.CutPrefix(f, "-modfile="); ok && v != "" && !filepath.IsAbs(v) && d.cwd != "" {
			d.flags[i] = "-modfile=" + filepath.Join(d.cwd, v)
		}
	}
	all := d.flags
	if d.tags != "" {
		all = append([]string{"-tags=" + d.tags}, all...)
	}
	for _, f := range all {
		if _, err := quoted.Join([]string{f}); err != nil {
			return fmt.Errorf("flag %s cannot be passed in GOFLAGS: it has both quote characters", f)
		}
	}
	return nil
}

// appendFlag appends one flag to a list of space-separated flags (GOFLAGS,
// split by the go command with cmd/internal/quoted). The flag is quoted if it
// needs to be.
func appendFlag(list, flag string) string {
	quotedFlag, err := quoted.Join([]string{flag})
	if err != nil {
		// setFlags refused a flag with both quote characters; only the
		// user's own GOFLAGS, taken as they are, get here.
		quotedFlag = flag
	}
	if list == "" {
		return quotedFlag
	}
	return list + " " + quotedFlag
}

// setEnv sets key=value in env, replacing an existing entry.
func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func (d *driver) command(args ...string) *exec.Cmd {
	return d.commandIn(d.cwd, args...)
}

func (d *driver) commandIn(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command(d.goCmd, args...)
	cmd.Dir = dir
	cmd.Env = d.env()
	return cmd
}

func (d *driver) goOutput(args ...string) ([]byte, error) {
	return d.goOutputIn(d.cwd, args...)
}

func (d *driver) goOutputIn(dir string, args ...string) ([]byte, error) {
	cmd := d.commandIn(dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("go %s: %s", strings.Join(args, " "), msg)
	}
	return out, nil
}

func (d *driver) runGo(args ...string) error {
	cmd := d.command(args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// listPackage is the subset of `go list -json` the driver needs. GoneFiles is
// added by the GONE go/build; a stock toolchain does not report it.
type listPackage struct {
	Dir          string      `json:"Dir"`
	ImportPath   string      `json:"ImportPath"`
	Name         string      `json:"Name"`
	Goroot       bool        `json:"Goroot"`
	Standard     bool        `json:"Standard"`
	DepOnly      bool        `json:"DepOnly"`
	Module       *listModule `json:"Module"`
	GoFiles      []string    `json:"GoFiles"`
	CgoFiles     []string    `json:"CgoFiles"`
	GoneFiles    []string    `json:"GoneFiles"`
	Imports      []string    `json:"Imports"`
	TestImports  []string    `json:"TestImports"`
	XTestImports []string    `json:"XTestImports"`
	Error        *struct {
		Err string `json:"Err"`
	} `json:"Error"`
	// BuildID is set by go list -export.
	BuildID string `json:"BuildID"`

	// raw is the package's JSON object as go list printed it, and order
	// its place in the output (dependencies first); both only in a list
	// made with -export (listRunPackages), for the generator list.
	raw   json.RawMessage
	order int
}

type listModule struct {
	Path string `json:"Path"`
	Main bool   `json:"Main"`
}

// listPackages runs `go list -deps -e -json` for patterns. With deps=false,
// dependencies are omitted. Patterns default to ./... .
func (d *driver) listPackages(patterns []string, deps bool) ([]*listPackage, error) {
	return d.listPackagesIn(d.cwd, patterns, deps)
}

// roundPackages returns what go list -deps would list for the patterns of a
// round: from runList while no generated file changed in this run, else
// from a new go list. A round's patterns are import paths (generationRounds)
// or, for .go files, the patterns of the run itself.
func (d *driver) roundPackages(patterns []string) ([]*listPackage, error) {
	if pkgs, ok := d.runListFor(patterns); ok {
		return pkgs, nil
	}
	return d.listPackages(patterns, true)
}

// runListFor returns what go list -deps would list for patterns, taken from
// runList: the packages patterns name and what they import, directly or
// not, the imports DepOnly. It reports false when runList cannot stand in:
// there is none, a generated file changed since it was made
// (runListStale), or a pattern is not an import path of it.
func (d *driver) runListFor(patterns []string) ([]*listPackage, bool) {
	if d.runList == nil || d.runListStale {
		return nil, false
	}
	if slices.Equal(patterns, d.runPatterns) {
		return d.runList, true
	}
	byPath := make(map[string]*listPackage, len(d.runList))
	for _, p := range d.runList {
		byPath[p.ImportPath] = p
	}
	own := make(map[string]bool, len(patterns))
	for _, pat := range patterns {
		if byPath[pat] == nil {
			return nil, false
		}
		own[pat] = true
	}
	seen := map[string]bool{}
	var walk func(path string)
	walk = func(path string) {
		p := byPath[path]
		if p == nil || seen[path] {
			return
		}
		seen[path] = true
		for _, imp := range p.Imports {
			walk(imp)
		}
	}
	for _, pat := range patterns {
		walk(pat)
	}
	var out []*listPackage
	for _, path := range slices.Sorted(maps.Keys(seen)) {
		c := *byPath[path]
		c.DepOnly = !own[path]
		out = append(out, &c)
	}
	return out, true
}

// listRunPackages lists the packages of a generate run: go list -deps
// -export, so that the rounds can take the export data of their
// dependencies and the generator list from it (runListFor) instead of a go
// list each. -export compiles every package; the rounds would compile them
// anyway, and go list -e reports a package that does not compile yet (it
// can refer to what a generator has not produced) instead of failing.
func (d *driver) listRunPackages(patterns []string) ([]*listPackage, error) {
	return d.goList(d.cwd, patterns, true, true)
}

func (d *driver) listPackagesIn(dir string, patterns []string, deps bool) ([]*listPackage, error) {
	return d.goList(dir, patterns, deps, false)
}

// goList runs go list -e -json for patterns in dir, with -deps and -export as
// deps and export say. With export, every package keeps its JSON object
// (listPackage.raw).
func (d *driver) goList(dir string, patterns []string, deps, export bool) ([]*listPackage, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	args := []string{"list", "-e", "-json"}
	if deps {
		args = append(args, "-deps")
	}
	if export {
		args = append(args, "-export")
	}
	// The query overlay of generate (D94); empty outside generate.
	args = append(args, d.genOverlayArgs()...)
	args = append(args, patterns...)
	out, err := d.goOutputIn(dir, args...)
	if err != nil {
		// `go list -e` still prints usable JSON for packages with errors.
		if len(bytes.TrimSpace(out)) == 0 {
			return nil, err
		}
	}

	dec := json.NewDecoder(bytes.NewReader(out))
	var pkgs []*listPackage
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decoding go list: %v", err)
		}
		var p listPackage
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("decoding go list: %v", err)
		}
		if export {
			p.raw, p.order = raw, len(pkgs)
		}
		pkgs = append(pkgs, &p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].ImportPath < pkgs[j].ImportPath })
	return pkgs, nil
}

// hashBytes returns the lowercase hex SHA-256 of data.
func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hashFile returns the lowercase hex SHA-256 of a file.
func hashFile(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	return hashBytes(data), nil
}
