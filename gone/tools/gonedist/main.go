// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command gonedist builds GONE distributions: a self-contained GOROOT for a
// target GOOS/GOARCH, an archive of it, and the native installer packages
// (msi for Windows, pkg for macOS, deb and rpm for Linux).
//
// It runs from the source tree with the toolchain built there
// (gone/scripts/rebuild.sh):
//
//	cd $GOROOT && GO111MODULE=off bin/go run ./gone/tools/gonedist [flags] [goos/goarch ...]
//
// gone/scripts/dist.sh does exactly that. With no target it builds for the
// host; "all" means every target in the targets list below.
//
// A distribution is what cmd/distpack puts into an official Go binary
// archive, plus GONE's own parts:
//
//   - the files git tracks in the tree and the new ones it does not ignore,
//     without the tools and extensions/vscode-gone submodules and
//     repository-only files: ignored build outputs, overlay manifests and
//     stray binaries of the checkout never ship;
//   - the files cmd/dist generates into src (zversion.go, ...);
//   - pkg/include, and pkg/tool/GOOS_GOARCH with the tools a build needs;
//   - bin/go, bin/gofmt, and GONE's bin/gone, bin/gonefmt, bin/gonepls.
//
// Every binary is cross-compiled by the host toolchain the way make.bash
// builds the target toolchain (CGO_ENABLED=0, -trimpath), into the staging
// directory: the checkout's own bin/ and pkg/ are not touched. gonepls is
// built from the tools submodule and needs its module dependencies (GOPROXY
// on the first build).
//
// Packages are built with external tools, found on PATH or given by flags:
// msi with WiX (wix, v4 or later), deb and rpm with nfpm, pkg with macOS's
// pkgbuild and productbuild (on a Mac only). A format whose tool is missing
// fails with the command to install it; -formats picks the formats.
//
// -stage DIR only stages the host toolchain into DIR; the install scripts
// use it, with -reuse to take the binaries the checkout already built.
package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// targets are the platforms of "all": the desktop platforms GONE supports.
var targets = []target{
	{"windows", "amd64"},
	{"windows", "arm64"},
	{"darwin", "amd64"},
	{"darwin", "arm64"},
	{"linux", "amd64"},
	{"linux", "arm64"},
}

// binCmds are the commands in bin/; distTools the tools in pkg/tool/GOOS_GOARCH.
// distTools follows toolsIncludedInDistpack in cmd/dist/build.go: other
// go tool commands are built on demand into the build cache.
var (
	binCmds   = []string{"cmd/go", "cmd/gofmt", "cmd/gone", "cmd/compile/gonefmt"}
	distTools = []string{"asm", "cgo", "compile", "cover", "fix", "link", "preprofile", "vet"}
)

// generated are the files cmd/dist writes into src. They are git-ignored, but
// a GOROOT needs them to build cmd from source (see cmd/distpack's srcArch).
var generated = []string{
	"src/cmd/cgo/zdefaultcc.go",
	"src/cmd/go/internal/cfg/zdefaultcc.go",
	"src/cmd/internal/objabi/zbootstrap.go",
	"src/go/build/zcgo.go",
	"src/internal/buildcfg/zbootstrap.go",
	"src/internal/runtime/sys/zversion.go",
	"src/time/tzdata/zzipdata.go",
}

// excluded are tracked paths that belong to the repository, not to a
// toolchain. A trailing slash excludes a directory.
var excluded = []string{
	".github/",
	".gitattributes",
	".gitignore",
	".gitmodules",
	".vscode/",
	"refactoring/",
}

// Install locations of the native packages. The extension looks for gonepls
// in them (extensions/vscode-gone, src/extension.js); keep them in sync.
const (
	linuxRoot  = "/usr/lib/gone"
	darwinRoot = "/usr/local/gone"
	winDirName = "Gone" // under Program Files
)

// distMarker marks a staged tree as a distribution: the install scripts copy
// such a tree as it is instead of staging a checkout.
const distMarker = ".gone-dist"

type target struct{ goos, goarch string }

func (t target) String() string { return t.goos + "/" + t.goarch }
func (t target) exe() string {
	if t.goos == "windows" {
		return ".exe"
	}
	return ""
}

var (
	flagOut       = flag.String("o", "", "output directory (default: GOROOT/pkg/gonedist)")
	flagFormats   = flag.String("formats", "archive,native", "comma-separated: archive, msi, pkg, deb, rpm, native (the target's own packages), all")
	flagVersion   = flag.String("version", "", "package version (default: from VERSION, go1.27.4 -> 1.27.4)")
	flagStage     = flag.String("stage", "", "only stage the toolchain into this directory (one target)")
	flagReuse     = flag.Bool("reuse", false, "take the host binaries from bin/ and pkg/tool/ instead of building them (host target only)")
	flagNoGonepls = flag.Bool("no-gonepls", false, "leave gonepls out")
	flagKeep      = flag.Bool("keep", false, "keep the staging directories under -o")
	flagWix       = flag.String("wix", "wix", "WiX command (msi)")
	flagNfpm      = flag.String("nfpm", "nfpm", "nfpm command (deb, rpm)")
	flagSign      = flag.String("sign", "", "macOS: Developer ID Installer identity for productbuild --sign")
	flagMaint     = flag.String("maintainer", "The GONE Authors", "deb/rpm maintainer")
	flagQuiet     = flag.Bool("q", false, "print only errors")
)

var (
	root      string // the GONE source tree
	hostGo    string // its bin/go
	goVersion string // first line of VERSION: go1.27.4
	modTime   time.Time
	pkgVer    string // package version: 1.27.4
	host      = target{runtime.GOOS, runtime.GOARCH}
)

func usage() {
	fmt.Fprintf(os.Stderr, "usage: gonedist [flags] [goos/goarch ... | all]\n\n")
	flag.PrintDefaults()
	os.Exit(2)
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("gonedist: ")
	flag.Usage = usage
	flag.Parse()

	var err error
	root, err = findRoot()
	if err != nil {
		log.Fatal(err)
	}
	hostGo = filepath.Join(root, "bin", "go"+host.exe())
	if !isFile(hostGo) {
		log.Fatalf("%s is not built: run gone/scripts/rebuild.sh", hostGo)
	}
	goVersion, modTime = readVersion()
	pkgVer = *flagVersion
	if pkgVer == "" {
		pkgVer = strings.TrimPrefix(goVersion, "go")
	}

	tgts, err := parseTargets(flag.Args())
	if err != nil {
		log.Fatal(err)
	}
	if *flagReuse && (len(tgts) != 1 || tgts[0] != host) {
		log.Fatalf("-reuse builds only the host target %s", host)
	}

	if *flagStage != "" {
		if len(tgts) != 1 {
			log.Fatal("-stage takes one target")
		}
		dir, err := filepath.Abs(*flagStage)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := stage(tgts[0], dir); err != nil {
			log.Fatal(err)
		}
		return
	}

	out := *flagOut
	if out == "" {
		out = filepath.Join(root, "pkg", "gonedist")
	}
	if out, err = filepath.Abs(out); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o777); err != nil {
		log.Fatal(err)
	}
	formats := strings.Split(*flagFormats, ",")
	for _, t := range tgts {
		if err := dist(t, out, formats); err != nil {
			log.Fatalf("%s: %v", t, err)
		}
	}
}

func note(format string, args ...any) {
	if !*flagQuiet {
		log.Printf(format, args...)
	}
}

// findRoot finds the GONE source tree: the directory with VERSION, src/ and
// gone/ that contains the current directory.
func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isFile(filepath.Join(dir, "VERSION")) && isFile(filepath.Join(dir, "src", "make.bash")) &&
			isFile(filepath.Join(dir, "gone", "tools", "gonedist", "main.go")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("not inside a GONE source tree")
		}
		dir = parent
	}
}

func readVersion() (string, time.Time) {
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		log.Fatal(err)
	}
	version, rest, _ := strings.Cut(string(data), "\n")
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for line := range strings.SplitSeq(rest, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "time" {
			if v, err := time.Parse(time.RFC3339, f[1]); err == nil {
				t = v
			}
		}
	}
	return strings.TrimSpace(version), t
}

func parseTargets(args []string) ([]target, error) {
	if len(args) == 0 {
		return []target{host}, nil
	}
	var out []target
	for _, a := range args {
		if a == "all" {
			out = append(out, targets...)
			continue
		}
		goos, goarch, ok := strings.Cut(a, "/")
		if !ok {
			return nil, fmt.Errorf("target %q: want goos/goarch or all", a)
		}
		t := target{goos, goarch}
		if !slices.Contains(targets, t) {
			return nil, fmt.Errorf("target %s is not supported (%v)", t, targets)
		}
		out = append(out, t)
	}
	return out, nil
}

// dist stages target t and writes the requested formats to out.
func dist(t target, out string, formats []string) error {
	want := map[string]bool{}
	for _, f := range formats {
		switch f = strings.TrimSpace(f); f {
		case "":
		case "all":
			want["archive"] = true
			fallthrough
		case "native":
			switch t.goos {
			case "windows":
				want["msi"] = true
			case "darwin":
				want["pkg"] = true
			case "linux":
				want["deb"], want["rpm"] = true, true
			}
		case "archive", "msi", "pkg", "deb", "rpm":
			want[f] = true
		default:
			return fmt.Errorf("unknown format %q", f)
		}
	}
	for f, goos := range map[string]string{"msi": "windows", "pkg": "darwin", "deb": "linux", "rpm": "linux"} {
		if want[f] && t.goos != goos {
			return fmt.Errorf("%s packages are for %s, not %s", f, goos, t.goos)
		}
	}

	// Missing tools fail before the build, not after it.
	if want["pkg"] && runtime.GOOS != "darwin" {
		return errors.New("pkg packages are built on macOS (pkgbuild, productbuild); the archive works on any host")
	}
	if want["msi"] {
		if _, err := lookTool(*flagWix, wixInstall); err != nil {
			return err
		}
	}
	if want["deb"] || want["rpm"] {
		if _, err := lookTool(*flagNfpm, nfpmInstall); err != nil {
			return err
		}
	}

	work, err := os.MkdirTemp(out, "stage-"+t.goos+"-"+t.goarch+"-")
	if err != nil {
		return err
	}
	if !*flagKeep {
		defer os.RemoveAll(work)
	}
	dir := filepath.Join(work, "gone")
	files, err := stage(t, dir)
	if err != nil {
		return err
	}

	base := fmt.Sprintf("gone%s.%s-%s", pkgVer, t.goos, t.goarch)
	if want["archive"] {
		if t.goos == "windows" {
			err = writeZip(filepath.Join(out, base+".zip"), dir, files)
		} else {
			err = writeTgz(filepath.Join(out, base+".tar.gz"), dir, files)
		}
		if err != nil {
			return err
		}
	}
	if want["msi"] {
		if err := buildMSI(t, work, dir, filepath.Join(out, base+".msi")); err != nil {
			return err
		}
	}
	for _, f := range []string{"deb", "rpm"} {
		if want[f] {
			if err := buildLinux(f, t, work, dir, files, out); err != nil {
				return err
			}
		}
	}
	if want["pkg"] {
		if err := buildPkg(t, work, dir, filepath.Join(out, base+".pkg")); err != nil {
			return err
		}
	}
	return nil
}

// file is one file of a distribution: its slash-separated path in the tree
// and its mode. The archive and package writers take the mode from here, not
// from the file system: a Windows host has no executable bits.
type file struct {
	name string
	mode fs.FileMode
}

// mode is the mode of a file in a distribution, as cmd/distpack sets it.
func mode(name string) fs.FileMode {
	switch {
	case strings.HasPrefix(name, "bin/"), strings.HasPrefix(name, "pkg/tool/"),
		strings.HasSuffix(name, ".bash"), strings.HasSuffix(name, ".sh"),
		strings.HasSuffix(name, ".pl"), strings.HasSuffix(name, ".rc"):
		return 0o755
	}
	if ok, _ := path.Match("go_*_*_exec", path.Base(name)); ok {
		return 0o755
	}
	return 0o644
}

// stage writes the toolchain for t into dir, which must not exist or be
// empty, and returns its files.
func stage(t target, dir string) ([]file, error) {
	if ents, err := os.ReadDir(dir); err == nil && len(ents) > 0 {
		return nil, fmt.Errorf("%s is not empty", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	note("staging %s in %s", t, dir)

	var files []file
	add := func(name string) {
		files = append(files, file{name, mode(name)})
	}

	// The source tree.
	tracked, err := trackedFiles()
	if err != nil {
		return nil, err
	}
	for _, name := range tracked {
		src := filepath.Join(root, filepath.FromSlash(name))
		fi, err := os.Lstat(src)
		if err != nil || !fi.Mode().IsRegular() {
			continue // a deleted file or a submodule
		}
		if err := copyFile(filepath.Join(dir, filepath.FromSlash(name)), src, mode(name)); err != nil {
			return nil, err
		}
		add(name)
	}
	for _, name := range generated {
		src := filepath.Join(root, filepath.FromSlash(name))
		if !isFile(src) {
			continue // not generated by this version of cmd/dist
		}
		if err := copyFile(filepath.Join(dir, filepath.FromSlash(name)), src, 0o644); err != nil {
			return nil, err
		}
		add(name)
	}
	if err := filepath.WalkDir(filepath.Join(root, "pkg", "include"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		name := filepath.ToSlash(rel)
		add(name)
		return copyFile(filepath.Join(dir, rel), p, mode(name))
	}); err != nil {
		return nil, err
	}

	// The binaries.
	toolDir := "pkg/tool/" + t.goos + "_" + t.goarch
	if *flagReuse {
		for _, cmd := range binCmds {
			name := "bin/" + path.Base(cmd) + t.exe()
			if err := copyFile(filepath.Join(dir, name), filepath.Join(root, name), 0o755); err != nil {
				return nil, fmt.Errorf("%v (run gone/scripts/rebuild.sh)", err)
			}
			add(name)
		}
		for _, tool := range distTools {
			name := toolDir + "/" + tool + t.exe()
			if err := copyFile(filepath.Join(dir, name), filepath.Join(root, name), 0o755); err != nil {
				return nil, fmt.Errorf("%v (run gone/scripts/rebuild.sh)", err)
			}
			add(name)
		}
	} else {
		note("building %s commands", t)
		env := buildEnv(t, false)
		if err := run(filepath.Join(root, "src"), env, hostGo, append([]string{"build", "-o", filepath.Join(dir, "bin") + string(filepath.Separator)}, binCmds...)...); err != nil {
			return nil, err
		}
		var tools []string
		for _, tool := range distTools {
			tools = append(tools, "cmd/"+tool)
		}
		if err := run(filepath.Join(root, "src"), env, hostGo, append([]string{"build", "-o", filepath.Join(dir, filepath.FromSlash(toolDir)) + string(filepath.Separator)}, tools...)...); err != nil {
			return nil, err
		}
		for _, cmd := range binCmds {
			add("bin/" + path.Base(cmd) + t.exe())
		}
		for _, tool := range distTools {
			add(toolDir + "/" + tool + t.exe())
		}
	}

	if !*flagNoGonepls {
		name := "bin/gonepls" + t.exe()
		switch {
		case *flagReuse && isFile(filepath.Join(root, name)):
			if err := copyFile(filepath.Join(dir, name), filepath.Join(root, name), 0o755); err != nil {
				return nil, err
			}
			add(name)
		case *flagReuse:
			note("warning: no %s: the distribution has no gonepls (run gone/scripts/install-gonepls.sh)", name)
		case !isFile(filepath.Join(root, "tools", "gopls", "gonepls", "main.go")):
			return nil, errors.New("no gonepls sources: git submodule update --init tools, or -no-gonepls")
		default:
			note("building %s gonepls", t)
			if err := run(filepath.Join(root, "tools", "gopls"), buildEnv(t, true), hostGo, "build", "-o", filepath.Join(dir, filepath.FromSlash(name)), "./gonepls"); err != nil {
				return nil, err
			}
			add(name)
		}
	}
	for _, f := range files {
		if strings.HasPrefix(f.name, "bin/") || strings.HasPrefix(f.name, "pkg/tool/") {
			os.Chmod(filepath.Join(dir, filepath.FromSlash(f.name)), 0o755)
		}
	}

	marker := fmt.Sprintf("gone-dist=1\nversion=%s\ngo=%s\ntarget=%s\n", pkgVer, goVersion, t)
	if err := os.WriteFile(filepath.Join(dir, distMarker), []byte(marker), 0o644); err != nil {
		return nil, err
	}
	add(distMarker)
	slices.SortFunc(files, func(a, b file) int { return strings.Compare(a.name, b.name) })

	// A host toolchain must find itself in the staged tree, not in root.
	if t == host {
		cmd := exec.Command(filepath.Join(dir, "bin", "go"+t.exe()), "env", "GOROOT")
		cmd.Env = cleanEnv()
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("staged go does not run: %v", err)
		}
		got := strings.TrimSpace(string(out))
		if !sameDir(got, dir) {
			return nil, fmt.Errorf("staged go finds GOROOT %s, want %s", got, dir)
		}
	}
	note("staged %d files", len(files))
	return files, nil
}

// trackedFiles lists the files of root that git tracks or would add (new
// files that are not ignored), without the excluded ones. A release is
// built from a clean checkout; in a working tree, a new script is part of
// the distribution before it is committed.
func trackedFiles() ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files in %s: %v (gonedist needs a git checkout)", root, err)
	}
	var names []string
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" || isExcluded(name) {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

func isExcluded(name string) bool {
	for _, x := range excluded {
		if name == x || strings.HasSuffix(x, "/") && strings.HasPrefix(name, x) {
			return true
		}
	}
	return false
}

// cleanEnv is the environment without the variables that would point the go
// command at another tree or target.
func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "GOROOT", "GOOS", "GOARCH", "GOBIN", "GOFLAGS", "GOEXPERIMENT", "CGO_ENABLED",
			"GO111MODULE", "GOWORK", "GOTOOLCHAIN", "GOAMD64", "GOARM64":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// buildEnv builds for t the way cmd/dist builds a release toolchain
// (toolenv in cmd/dist/build.go): static, trimmed, no DWARF in cmd.
func buildEnv(t target, module bool) []string {
	env := append(cleanEnv(),
		"GOROOT="+root,
		"GOOS="+t.goos,
		"GOARCH="+t.goarch,
		"CGO_ENABLED=0",
		"GOTOOLCHAIN=local",
		"GOWORK=off",
		"GOFLAGS=-trimpath -ldflags=-w -gcflags=cmd/...=-dwarf=false",
	)
	if module {
		env = append(env, "GO111MODULE=on")
	}
	return env
}

func run(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %v", filepath.Base(name), strings.Join(args, " "), err)
	}
	return nil
}

func copyFile(dst, src string, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, perm)
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

func sameDir(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

// Archives: a gone/ top directory, like go/ in a Go archive.

func writeZip(name, dir string, files []file) error {
	note("writing %s", name)
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	for _, file := range files {
		h := &zip.FileHeader{Name: "gone/" + file.name, Method: zip.Deflate, Modified: modTime}
		h.SetMode(file.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			f.Close()
			return err
		}
		if err := copyInto(w, filepath.Join(dir, filepath.FromSlash(file.name))); err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeTgz(name, dir string, files []file) error {
	note("writing %s", name)
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err := writeTar(zw, "gone/", dir, files); err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// writeTar writes files under prefix, with their directories.
func writeTar(w io.Writer, prefix, dir string, files []file) error {
	tw := tar.NewWriter(w)
	dirs := map[string]bool{}
	var addDir func(d string) error
	addDir = func(d string) error {
		if d == "." || d == "" || dirs[d] {
			return nil
		}
		if err := addDir(path.Dir(d)); err != nil {
			return err
		}
		dirs[d] = true
		return tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: prefix + d + "/", Mode: 0o755, ModTime: modTime, Uname: "root", Gname: "root"})
	}
	if prefix != "" {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: prefix, Mode: 0o755, ModTime: modTime, Uname: "root", Gname: "root"}); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := addDir(path.Dir(file.name)); err != nil {
			return err
		}
		p := filepath.Join(dir, filepath.FromSlash(file.name))
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		h := &tar.Header{Typeflag: tar.TypeReg, Name: prefix + file.name, Mode: int64(file.mode), Size: fi.Size(), ModTime: modTime, Uname: "root", Gname: "root"}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if err := copyInto(tw, p); err != nil {
			return err
		}
	}
	return tw.Close()
}

func copyInto(w io.Writer, name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

const (
	wixInstall  = "dotnet tool install --global wix --version 6.*, or -wix PATH"
	nfpmInstall = "go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest, or -nfpm PATH"
)

// lookTool finds an external packaging tool or explains how to get it.
func lookTool(name, install string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s not found (%s)", name, install)
	}
	return p, nil
}

// msi: WiX v4 or later. Per-machine install into Program Files\Gone; bin\
// goes first on the system PATH, as the Go installer puts Go's bin on it.

// upgradeCodes keep one product per architecture across versions: a new msi
// replaces the installed one (MajorUpgrade). Never change them.
var upgradeCodes = map[string]string{
	"amd64": "{6E1E6C7B-3D7C-4F0E-9B3B-2B1C5B8E0A11}",
	"arm64": "{6E1E6C7B-3D7C-4F0E-9B3B-2B1C5B8E0A12}",
}

const wxsTemplate = `<?xml version="1.0" encoding="utf-8"?>
<!-- Generated by gone/tools/gonedist. -->
<Wix xmlns="http://wixtoolset.org/schemas/v4/wxs">
  <Package Name="GONE {{.Version}}" Manufacturer="The GONE Authors" Version="{{.MsiVersion}}"
           UpgradeCode="{{.UpgradeCode}}" Scope="perMachine" Compressed="yes" Language="1033">
    <SummaryInformation Description="GONE {{.Version}} toolchain ({{.Target}})" />
    <MajorUpgrade AllowSameVersionUpgrades="yes"
                  DowngradeErrorMessage="A newer version of GONE is already installed." />
    <MediaTemplate EmbedCab="yes" CompressionLevel="high" />
    <Property Id="ARPHELPLINK" Value="https://github.com/igadmg/go" />
    <Property Id="ARPURLINFOABOUT" Value="https://github.com/igadmg/go" />
    <Property Id="ARPNOMODIFY" Value="1" />

    <StandardDirectory Id="ProgramFiles64Folder">
      <Directory Id="INSTALLDIR" Name="{{.DirName}}" />
    </StandardDirectory>

    <Feature Id="Gone" Title="GONE" AllowAbsent="no">
      <Files Directory="INSTALLDIR" Include="{{.Stage}}\**" />
      <Component Id="Path" Directory="INSTALLDIR" Guid="{{.PathGuid}}">
        <RegistryValue Root="HKLM" Key="Software\GONE" Name="InstallDir" Type="string" Value="[INSTALLDIR]" KeyPath="yes" />
        <Environment Id="Path" Name="PATH" Value="[INSTALLDIR]bin" Part="first" Action="set" System="yes" Permanent="no" />
      </Component>
    </Feature>
  </Package>
</Wix>
`

var pathGuids = map[string]string{
	"amd64": "{0B5F2A61-7C1D-4E52-A3E4-6F0D2C9B7A21}",
	"arm64": "{0B5F2A61-7C1D-4E52-A3E4-6F0D2C9B7A22}",
}

// msiVersion is version as an MSI ProductVersion: up to three numbers, the
// third below 65536. Only the leading numbers count: 1.28rc1 is 1.28.0, which
// the release replaces (AllowSameVersionUpgrades), not 1.28.1.
func msiVersion(version string) (string, error) {
	numbers := version
	if i := strings.IndexFunc(version, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }); i >= 0 {
		numbers = version[:i]
	}
	parts := strings.FieldsFunc(numbers, func(r rune) bool { return r == '.' })
	if len(parts) == 0 {
		return "", fmt.Errorf("version %q has no numbers for the msi", version)
	}
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	return strings.Join(parts[:3], "."), nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func buildMSI(t target, work, dir, out string) error {
	wix, err := lookTool(*flagWix, wixInstall)
	if err != nil {
		return err
	}
	mv, err := msiVersion(pkgVer)
	if err != nil {
		return err
	}
	r := strings.NewReplacer(
		"{{.Version}}", xmlEscape(pkgVer),
		"{{.MsiVersion}}", mv,
		"{{.UpgradeCode}}", upgradeCodes[t.goarch],
		"{{.PathGuid}}", pathGuids[t.goarch],
		"{{.Target}}", t.String(),
		"{{.DirName}}", winDirName,
		"{{.Stage}}", xmlEscape(dir),
	)
	wxs := filepath.Join(work, "gone.wxs")
	if err := os.WriteFile(wxs, []byte(r.Replace(wxsTemplate)), 0o644); err != nil {
		return err
	}
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[t.goarch]
	note("writing %s", out)
	return run(work, os.Environ(), wix, "build", "-arch", arch, "-pdbtype", "none", "-o", out, wxs)
}

// deb and rpm: nfpm. The tree goes to /usr/lib/gone, and
// /etc/profile.d/gone.sh puts its bin/ first on PATH of login shells.

const profileScript = `# GONE toolchain, installed by the gone package.
case ":${PATH}:" in
*:` + linuxRoot + `/bin:*) ;;
*) PATH="` + linuxRoot + `/bin:${PATH}"; export PATH ;;
esac
`

func buildLinux(format string, t target, work, dir string, files []file, out string) error {
	nfpm, err := lookTool(*flagNfpm, nfpmInstall)
	if err != nil {
		return err
	}
	profile := filepath.Join(work, "gone.sh")
	if err := os.WriteFile(profile, []byte(profileScript), 0o644); err != nil {
		return err
	}
	cfg := filepath.Join(work, "nfpm.yaml")
	f, err := os.Create(cfg)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	fmt.Fprintf(w, "# Generated by gone/tools/gonedist.\n")
	fmt.Fprintf(w, "name: gone\narch: %s\nplatform: linux\nversion: %s\n", t.goarch, q(pkgVer))
	fmt.Fprintf(w, "section: devel\npriority: optional\n")
	fmt.Fprintf(w, "maintainer: %s\nvendor: The GONE Authors\n", q(*flagMaint))
	fmt.Fprintf(w, "homepage: https://github.com/igadmg/go\nlicense: BSD-3-Clause\n")
	fmt.Fprintf(w, "description: |-\n  GONE toolchain: Go with ECS declarations, bits types and gone annotations.\n  The go command, the gone driver, gonefmt and the gonepls language server, in %s.\n", linuxRoot)
	fmt.Fprintf(w, "contents:\n")
	for _, file := range files {
		fmt.Fprintf(w, "  - src: %s\n    dst: %s\n    file_info:\n      mode: 0%o\n      mtime: %s\n",
			q(filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(file.name)))),
			q(linuxRoot+"/"+file.name), file.mode, modTime.Format(time.RFC3339))
	}
	fmt.Fprintf(w, "  - src: %s\n    dst: /etc/profile.d/gone.sh\n    type: config\n    file_info:\n      mode: 0644\n", q(filepath.ToSlash(profile)))
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	note("writing %s package for %s", format, t)
	return run(work, os.Environ(), nfpm, "package", "--config", cfg, "--packager", format, "--target", out)
}

// pkg: pkgbuild and productbuild, macOS only. The tree goes to
// /usr/local/gone and /etc/paths.d/gone puts its bin/ on PATH, as the Go
// installer does for /usr/local/go.

const preinstall = `#!/bin/sh
# Remove the previous GONE installed by this package.
GONEROOT=` + darwinRoot + `
if [ -f "$GONEROOT/` + distMarker + `" ]; then
	rm -rf "$GONEROOT"
fi
exit 0
`

func buildPkg(t target, work, dir, out string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("pkg packages are built on macOS (pkgbuild, productbuild); the archive works on any host")
	}
	pkgbuild, err := lookTool("pkgbuild", "Xcode command line tools")
	if err != nil {
		return err
	}
	productbuild, err := lookTool("productbuild", "Xcode command line tools")
	if err != nil {
		return err
	}
	payload := filepath.Join(work, "payload")
	if err := os.MkdirAll(filepath.Join(payload, "etc", "paths.d"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(payload, "etc", "paths.d", "gone"), []byte(darwinRoot+"/bin\n"), 0o644); err != nil {
		return err
	}
	dst := filepath.Join(payload, filepath.FromSlash(strings.TrimPrefix(darwinRoot, "/")))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(dir, dst); err != nil {
		return err
	}
	defer os.Rename(dst, dir)
	scripts := filepath.Join(work, "scripts")
	if err := os.MkdirAll(scripts, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(scripts, "preinstall"), []byte(preinstall), 0o755); err != nil {
		return err
	}
	component := filepath.Join(work, "gone-component.pkg")
	id := "io.github.igadmg.gone"
	if err := run(work, os.Environ(), pkgbuild, "--root", payload, "--identifier", id, "--version", pkgVer,
		"--install-location", "/", "--scripts", scripts, component); err != nil {
		return err
	}
	args := []string{"--package", component, "--identifier", id, "--version", pkgVer}
	if *flagSign != "" {
		args = append(args, "--sign", *flagSign)
	}
	note("writing %s", out)
	return run(work, os.Environ(), productbuild, append(args, out)...)
}
