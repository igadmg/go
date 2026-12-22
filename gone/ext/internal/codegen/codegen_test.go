// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import (
	"strings"
	"testing"
)

func TestLookupTag(t *testing.T) {
	const multi = "ecs:\"transient\" gog:\"input: {\n\tKey: [ 'input.KeySet${key}' ],\n}\""
	for _, tt := range []struct {
		tag, key, want string
		ok             bool
	}{
		{``, "gog", "", false},
		{`gog:"new"`, "gog", "new", true},
		{`ecs:"a" gog:""`, "gog", "", true},
		{`ecs:"a"`, "gog", "", false},
		{multi, "gog", "input: {\n\tKey: [ 'input.KeySet${key}' ],\n}", true},
		{multi, "ecs", "transient", true},
		{`gog:"new: '#\"a\\b\"'"`, "gog", `new: '#"a\b"'`, true},
		{`gog:"new: '#\"\n\"'"`, "gog", `new: '#"\n"'`, true},
		{`a comment`, "gog", "", false},
	} {
		got, ok, err := LookupTag(tt.tag, tt.key)
		if err != nil || ok != tt.ok || got != tt.want {
			t.Errorf("LookupTag(%q, %s) = %q, %v, %v; want %q, %v", tt.tag, tt.key, got, ok, err, tt.want, tt.ok)
		}
	}
	for _, tag := range []string{`gog: "new"`, `gog:"new`, `ecs:"a", gog:"new"`, `gog:new`} {
		if v, _, err := LookupTag(tag, "gog"); err == nil {
			t.Errorf("LookupTag(%q) = %q, no error", tag, v)
		}
	}
}

func TestExportName(t *testing.T) {
	for in, want := range map[string]string{"a": "A", "Abc": "Abc", "élan": "Élan", "_x": "P_x", "世": "P世"} {
		if got := ExportName(in); got != want {
			t.Errorf("ExportName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNames(t *testing.T) {
	n := LocalNames("s")
	if got := n.Fresh("", "s", "_") + n.Fresh("", "s", "_") + n.Fresh("_", "x", "") + n.Fresh("_", "x", ""); got != "s_s__x_x" {
		t.Errorf("fresh names = %s", got)
	}
	if err := n.Declare("y", "A.y"); err != nil {
		t.Error(err)
	}
	if err := n.Declare("y", "B.y"); err == nil || !strings.Contains(err.Error(), "B.y: generated name y clashes with the name generated for A.y") {
		t.Errorf("a second y: %v", err)
	}
}
