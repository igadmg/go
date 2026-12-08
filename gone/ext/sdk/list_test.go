// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadList(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "list.json")
	stream := `{"ImportPath": "a", "Export": "a.x", "DepOnly": true}
{"ImportPath": "b", "Name": "b", "GoFiles": ["b.go"]}
`
	if err := os.WriteFile(name, []byte(stream), 0o666); err != nil {
		t.Fatal(err)
	}
	list, err := readList(name)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Export != "a.x" || !list[0].DepOnly || list[1].GoFiles[0] != "b.go" {
		t.Errorf("readList = %+v", list)
	}

	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := readList(empty); err == nil {
		t.Error("readList of an empty file: no error")
	}
	if _, err := readList(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("readList of a missing file: no error")
	}
}
