// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"cmd/internal/objabi"
)

// gone/tools/querygen is outside cmd and spells the meta file itself: it
// must spell it as objabi does (H8).
func TestQuerygenMetaFileName(t *testing.T) {
	src, err := os.ReadFile("../../../gone/tools/querygen/main.go")
	if err != nil {
		t.Skipf("querygen source: %v", err)
	}
	if !strings.Contains(string(src), strconv.Quote(objabi.GoneMetaFile)) {
		t.Errorf("gone/tools/querygen does not read %s", objabi.GoneMetaFile)
	}
}

// Round entries of the cache that no run used for cacheMaxAge are removed;
// fresh ones and other files stay (D12).
func TestCollectCache(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-cacheMaxAge - time.Hour)
	files := map[string]bool{
		"materialize-old.hash": false,
		"overlay-old.json":     false,
		"materialize-new.hash": true,
		"overlay-new.json":     true,
		"other-old.json":       true,
	}
	for name := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o666); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(strings.TrimSuffix(strings.TrimSuffix(name, ".hash"), ".json"), "old") {
			os.Chtimes(path, old, old)
		}
	}
	// Package entries of the materialize cache: directories under mat/.
	for _, name := range []string{"old", "new"} {
		path := filepath.Join(dir, "mat", name)
		if err := os.MkdirAll(filepath.Join(path, "example.com_p"), 0o777); err != nil {
			t.Fatal(err)
		}
		if name == "old" {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
		files[filepath.Join("mat", name)] = name == "new"
	}
	d := &driver{cache: dir}
	d.collectCache()
	for name, keep := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if (err == nil) != keep {
			t.Errorf("%s: kept = %v, want %v", name, err == nil, keep)
		}
	}
}

// A round takes its packages from the run's go list while no generated file
// changed: its patterns are its own, their imports are DepOnly (D3).
func TestRoundPackagesFromRunList(t *testing.T) {
	d := &driver{
		runList: []*listPackage{
			{ImportPath: "a", Imports: []string{"b"}},
			{ImportPath: "b", Imports: []string{"fmt"}},
			{ImportPath: "c", Imports: []string{"a"}},
			{ImportPath: "fmt", DepOnly: true},
		},
		runPatterns: []string{"./..."},
	}
	pkgs, err := d.roundPackages([]string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pkgs {
		got = append(got, p.ImportPath+":"+strconv.FormatBool(p.DepOnly))
	}
	if want := "a:false b:true fmt:true"; strings.Join(got, " ") != want {
		t.Errorf("round a = %s, want %s", strings.Join(got, " "), want)
	}
	if d.runList[1].DepOnly {
		t.Error("the run list was changed")
	}
	if pkgs, _ := d.roundPackages([]string{"./..."}); len(pkgs) != 4 {
		t.Errorf("the run's own patterns: %d packages, want the run list", len(pkgs))
	}
}

func TestWithoutOverlayFlag(t *testing.T) {
	env := withoutOverlayFlag([]string{"A=1", "GOFLAGS=-mod=mod -overlay=/x.json -tags=t"})
	if env[0] != "A=1" || env[1] != "GOFLAGS=-mod=mod -tags=t" {
		t.Errorf("withoutOverlayFlag = %q", env)
	}
}

// TestGeneratorListReused checks that the generators of a round share one
// go list (GONE_LIST) until a generated file changes.
func TestGeneratorListReused(t *testing.T) {
	d := &driver{cache: t.TempDir(), goCmd: filepath.Join(t.TempDir(), "no-go")}
	d.genList, d.genListPatterns, d.genListChanges = "list.json", []string{"p"}, 0
	if got, err := d.generatorList([]string{"p"}); err != nil || got != "list.json" {
		t.Fatalf("generatorList = %q, %v; want the saved list", got, err)
	}
	if _, err := d.generatorList([]string{"q"}); err == nil {
		t.Error("generatorList of other patterns did not list again")
	}
	d.changes++
	if _, err := d.generatorList([]string{"p"}); err == nil {
		t.Error("generatorList after a written file did not list again")
	}
}
