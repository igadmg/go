// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package objabi

import (
	"strings"
	"testing"
)

func TestGonePathName(t *testing.T) {
	for path, want := range map[string]string{
		"":                          "pkg",
		"main":                      "main",
		"gone.test/demo/events":     "gone.test_demo_events",
		"example.com/a_b":           "example.com_a!_b",
		"github.com/BurntSushi/x-y": "github.com_!burnt!sushi_x-y",
		`c:\gen`:                    "c!!3a!!5cgen",
		"p [p.test]":                "p!!20[p.test]",
	} {
		if got := GonePathName(path); got != want {
			t.Errorf("GonePathName(%q) = %q, want %q", path, got, want)
		}
	}

	// Every short path over the characters that are escaped, or that an
	// escape consists of, has a name of its own, whatever the case.
	names := map[string]string{"": ""}
	paths := []string{""}
	for range 4 {
		var next []string
		for _, p := range paths {
			for _, c := range `/_!Aa2:1` {
				next = append(next, p+string(c))
			}
		}
		for _, p := range next {
			name := strings.ToLower(GonePathName(p))
			if other, ok := names[name]; ok {
				t.Fatalf("GonePathName: %q and %q are both %q", other, p, name)
			}
			names[name] = p
		}
		paths = next
	}
}
