// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gonetest has the helpers that the tests of cmd/gone and of the
// GONE parts of cmd/compile share.
package gonetest

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// TempDir is t.TempDir for the trees and caches that the tests write. On
// Windows a file deleted while an outside program (a virus scanner, an
// indexer) has it open stays in its directory until that handle is closed,
// so removing the directory fails with "not empty" for a moment. The cleanup
// of t.TempDir does not retry that error and fails the test; TempDir empties
// the directory before it.
func TempDir(t testing.TB) string {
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
