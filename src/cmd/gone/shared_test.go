// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// These tests are about what several gone commands of a module share (R64,
// R65).

func TestWithLock(t *testing.T) {
	cache := filepath.Join(tempDir(t), "cache")
	var inside, ran atomic.Int32
	done := make(chan error)
	for range 4 {
		d := &driver{cache: cache}
		go func() {
			done <- d.withLock(func() error {
				if inside.Add(1) != 1 {
					t.Error("two commands generate at once")
				}
				time.Sleep(10 * time.Millisecond)
				inside.Add(-1)
				ran.Add(1)
				return nil
			})
		}()
	}
	for range 4 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if ran.Load() != 4 {
		t.Errorf("%d of 4 commands ran", ran.Load())
	}
}

// A generator that ran while another one did not is seen in the count of
// runs: the second build of the same patterns takes the fast path once the
// first one is done.
func TestConcurrentBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generator")
	}
	root, _, count := freshModule(t)
	cache := tempDir(t)
	done := make(chan error)
	for range 3 {
		d := newFreshDriver(t, root, cache)
		go func() { done <- d.generateFast([]string{"./..."}) }()
	}
	for range 3 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	runs := count()
	if err := newFreshDriver(t, root, tempDir(t)).generateFast([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	if one := count() - runs; runs != one {
		t.Errorf("three builds at once ran the generator %d times, one build %d", runs, one)
	}
}

func TestWriteFileKeepsUnchanged(t *testing.T) {
	name := filepath.Join(tempDir(t), "f")
	write := func(data string) time.Time {
		t.Helper()
		if err := writeFile(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		return fi.ModTime()
	}
	write("a")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(name, old, old); err != nil {
		t.Fatal(err)
	}
	if got := write("a"); time.Since(got) < time.Minute {
		t.Error("the same data was written again")
	}
	if got := write("b"); time.Since(got) > time.Minute {
		t.Error("new data was not written")
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(name), "*")); len(files) != 1 {
		t.Errorf("files left: %v", files)
	}
}

// go env -w GOOS=... changes what a build makes, and no variable tells.
func TestGoEnvFileInKeys(t *testing.T) {
	root := tempDir(t)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "goenv")
	t.Setenv("GOENV", file)
	keys := func(data string) []string {
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		d := newFreshDriver(t, root, tempDir(t))
		p := &listPackage{ImportPath: "example.com/m", Dir: root}
		pkgs := []*listPackage{p}
		mat, err := d.packageKeys(pkgs, pkgs, nil)
		if err != nil {
			t.Fatal(err)
		}
		return []string{d.fastKey(nil), mat[p.ImportPath]}
	}
	a, b := keys("GOOS=linux\n"), keys("GOOS=windows\n")
	for i := range a {
		if a[i] == b[i] {
			t.Errorf("key %d is the same for two go env files", i)
		}
	}
	if again := keys("GOOS=linux\n"); again[0] != a[0] {
		t.Error("the fast key differs for the same go env file")
	}
}

func TestGorootGonePackages(t *testing.T) {
	goroot := tempDir(t)
	add := func(name string) {
		name = filepath.Join(goroot, "src", name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add("a/x.gone")
	add("b/c/y.gone")
	add("b/testdata/z.gone")
	add("d/d.go")
	cache := tempDir(t)
	want := func(tool string, want ...string) {
		t.Helper()
		got, err := (&driver{cache: cache, goCmd: "go", toolID: tool}).gorootGonePackages(goroot)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("packages of %s are %v, %v; want %v", tool, got, err, want)
		}
	}
	want("one", "a", "b/c")
	add("d/d.gone")
	want("one", "a", "b/c") // kept
	want("two", "a", "b/c", "d")
	if err := os.Remove(filepath.Join(goroot, "src", "a", "x.gone")); err != nil {
		t.Fatal(err)
	}
	want("two", "b/c", "d")
}
