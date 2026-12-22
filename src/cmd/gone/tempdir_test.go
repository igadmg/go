// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// tempDir is t.TempDir for the trees and caches the driver tests write. On
// Windows a file deleted while an outside program (a virus scanner, an
// indexer) has it open stays in its directory until that handle is closed,
// so removing the directory fails with "not empty" for a moment. The cleanup
// of t.TempDir does not retry that error and fails the test; tempDir empties
// the directory before it.
func tempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Cleanup(func() {
			for wait := 10 * time.Millisecond; wait < 3*time.Second; wait *= 2 {
				err := os.RemoveAll(dir)
				if err == nil {
					return
				}
				t.Logf("removing %s: %v; trying again", dir, err)
				time.Sleep(wait)
			}
		})
	}
	return dir
}
