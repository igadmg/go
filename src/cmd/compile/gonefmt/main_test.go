// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cmd/internal/gonetest"
)

// The syntax printer drops comments, so -w and -o must refuse to write a file
// that has any; otherwise gonefmt -w would destroy them.
func TestWriteRefusesToDropComments(t *testing.T) {
	for _, src := range []string{
		"//go:build linux\n\npackage x\n\nvar  a = 1\n",
		"package x\n\n// Doc.\nvar  a = 1\n",
		"package x\n\nvar  a = 1 /* trailing */\n",
	} {
		for _, mode := range []string{"w", "o"} {
			dir := gonetest.TempDir(t)
			name := filepath.Join(dir, "x.go")
			if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			target := name
			setFlags(t, mode, filepath.Join(dir, "out.go"))
			if mode == "o" {
				target = *out
			}

			err := formatFile(name)
			if err == nil || !strings.Contains(err.Error(), "refusing to write") {
				t.Errorf("-%s %q: err = %v, want a refusal", mode, src, err)
			}
			got, _ := os.ReadFile(name)
			if string(got) != src {
				t.Errorf("-%s modified the source file:\n%s", mode, got)
			}
			if mode == "o" {
				if _, err := os.Stat(target); err == nil {
					t.Errorf("-o wrote %s", target)
				}
			}
		}
	}
}

func TestWriteWithoutComments(t *testing.T) {
	name := filepath.Join(gonetest.TempDir(t), "x.go")
	if err := os.WriteFile(name, []byte("package x\n\nvar  a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	setFlags(t, "w", "")
	if err := formatFile(name); err != nil {
		t.Fatalf("formatFile: %v", err)
	}
	got, _ := os.ReadFile(name)
	if string(got) != "package x\n\nvar a = 1\n" {
		t.Errorf("formatted file = %q", got)
	}
}

func setFlags(t *testing.T, mode, outName string) {
	oldList, oldWrite, oldOut := *list, *write, *out
	t.Cleanup(func() { *list, *write, *out = oldList, oldWrite, oldOut })
	*list, *write, *out = false, mode == "w", ""
	if mode == "o" {
		*out = outName
	}
}
