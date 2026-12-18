// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSplitPatterns(t *testing.T) {
	got := splitPatterns(" ./... , ./cmd/foo,, ")
	want := []string{"./...", "./cmd/foo"}
	if !slices.Equal(got, want) {
		t.Fatalf("splitPatterns = %q, want %q", got, want)
	}
}

func TestReadOverlay(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "overlay.json")
	data := `{"Replace":{"/p/zz.go":"/cache/p.go","/p/0.gen_x.go":"/cache/out/p/0.gen_x.go"},"Gone":{"/p/p.gone":"/p/zz.go"},"Build":{"/p/0.gen_x.go":"/cache/out/p/0.gen_x.go"}}`
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	ov, err := readOverlay(name)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Replace["/p/zz.go"] != "/cache/p.go" || ov.Gone["/p/p.gone"] != "/p/zz.go" || ov.Build["/p/0.gen_x.go"] != "/cache/out/p/0.gen_x.go" {
		t.Fatalf("readOverlay = %+v", ov)
	}

	ov, err = readOverlay("")
	if err != nil || ov.Replace == nil || ov.Gone == nil || ov.Build == nil || len(ov.Replace)+len(ov.Gone)+len(ov.Build) != 0 {
		t.Fatalf("empty overlay = %+v, %v", ov, err)
	}
}

func TestEnvWithOverlay(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=mod -overlay=/old.json")
	env := envWithOverlay("/new.json")
	var got string
	for _, kv := range env {
		if strings.HasPrefix(kv, "GOFLAGS=") {
			got = strings.TrimPrefix(kv, "GOFLAGS=")
		}
	}
	if !strings.Contains(got, "-mod=mod") || strings.Contains(got, "/old.json") || !strings.Contains(got, "-overlay=/new.json") {
		t.Fatalf("GOFLAGS = %q", got)
	}
}
