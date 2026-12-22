// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Everything here runs in temporary directories: the tests set root to one,
// and never build or stage a toolchain.
func setRoot(t *testing.T, files map[string]string) {
	t.Helper()
	old := root
	t.Cleanup(func() { root = old })
	root = t.TempDir()
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMsiVersion(t *testing.T) {
	for _, tc := range []struct{ version, want string }{
		{"1.27.5", "1.27.5"},
		{"1.28", "1.28.0"},
		{"1.27.5.3", "1.27.5"},
		// A pre-release comes before 1.28.1 and is replaced by 1.28.0: the
		// msi upgrades to the same version.
		{"1.28rc1", "1.28.0"},
		{"1.28beta2", "1.28.0"},
		{"1.28-devel_0123abc", "1.28.0"},
		{"1.27.5-gone.2", "1.27.5"},
	} {
		got, err := msiVersion(tc.version)
		if err != nil || got != tc.want {
			t.Errorf("msiVersion(%q) = %q, %v, want %q", tc.version, got, err, tc.want)
		}
	}
	for _, version := range []string{"", "devel", "devel go1.28"} {
		if got, err := msiVersion(version); err == nil {
			t.Errorf("msiVersion(%q) = %q, want an error", version, got)
		}
	}
}

func TestReadVersion(t *testing.T) {
	setRoot(t, map[string]string{"VERSION": "go1.27.5\ntime 2026-05-01T10:20:30Z\n"})
	version, tm := readVersion()
	if want := time.Date(2026, 5, 1, 10, 20, 30, 0, time.UTC); version != "go1.27.5" || !tm.Equal(want) {
		t.Errorf("readVersion = %q, %v, want go1.27.5, %v", version, tm, want)
	}
}

func TestParseTargets(t *testing.T) {
	for _, tc := range []struct {
		args string
		want []target
	}{
		{"", []target{host}},
		{"linux/arm64 windows/amd64", []target{{"linux", "arm64"}, {"windows", "amd64"}}},
		{"all", targets},
	} {
		got, err := parseTargets(strings.Fields(tc.args))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("parseTargets(%q) = %v, %v, want %v", tc.args, got, err, tc.want)
		}
	}
	for _, arg := range []string{"linux", "plan9/amd64", "linux/amd64/v3"} {
		if got, err := parseTargets([]string{arg}); err == nil {
			t.Errorf("parseTargets(%q) = %v, want an error", arg, got)
		}
	}
}

func TestMode(t *testing.T) {
	for name, want := range map[string]fs.FileMode{
		"bin/go":                       0o755,
		"pkg/tool/linux_amd64/link":    0o755,
		"src/make.bash":                0o755,
		"gone/scripts/install.sh":      0o755,
		"misc/go_android_exec/main.go": 0o644,
		"lib/wasm/go_js_wasm_exec":     0o755,
		"src/fmt/print.go":             0o644,
	} {
		if got := mode(name); got != want {
			t.Errorf("mode(%q) = %o, want %o", name, got, want)
		}
	}
}

// A distribution has the tracked and the new files, not the ignored ones and
// not those of the repository.
func TestTrackedFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	setRoot(t, map[string]string{
		".gitignore":            "*.tmp\n",
		".github/x.yml":         "x",
		"refactoring/a.md":      "x",
		"src/a.go":              "x",
		"src/b c.go":            "x",
		"src/junk.tmp":          "x",
		"src/refactoring/ok.go": "x",
	})
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	got, err := trackedFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"src/a.go", "src/b c.go", "src/refactoring/ok.go"}; !slices.Equal(got, want) {
		t.Errorf("trackedFiles = %q, want %q", got, want)
	}
}

// The archives have a gone/ top directory and the modes of the file list,
// not those of the disk.
func TestArchives(t *testing.T) {
	setRoot(t, map[string]string{"bin/go": "binary", "src/fmt/print.go": "package fmt\n"})
	files := []file{{"bin/go", 0o755}, {"src/fmt/print.go", 0o644}}
	want := []string{"gone/bin/go -rwxr-xr-x binary", "gone/src/fmt/print.go -rw-r--r-- package fmt\n"}
	quiet := *flagQuiet
	*flagQuiet = true
	defer func() { *flagQuiet = quiet }()
	read := func(name string, mode fs.FileMode, r io.Reader) string {
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		return name + " " + mode.String() + " " + string(data)
	}
	name := filepath.Join(t.TempDir(), "x.zip")
	if err := writeZip(name, root, files); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var got []string
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, read(f.Name, f.Mode(), r))
	}
	if !slices.Equal(got, want) {
		t.Errorf("zip: %q, want %q", got, want)
	}

	name = filepath.Join(t.TempDir(), "x.tar.gz")
	if err := writeTgz(name, root, files); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	got = nil
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeDir {
			dirs = append(dirs, h.Name)
			continue
		}
		got = append(got, read(h.Name, h.FileInfo().Mode(), tr))
	}
	if !slices.Equal(got, want) {
		t.Errorf("tar: %q, want %q", got, want)
	}
	if want := []string{"gone/", "gone/bin/", "gone/src/", "gone/src/fmt/"}; !slices.Equal(dirs, want) {
		t.Errorf("tar directories: %q, want %q", dirs, want)
	}
}
