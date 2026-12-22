// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// errLocked is what tryLock returns while another process has the lock.
var errLocked = errors.New("locked")

// withLock runs f while no other gone command generates in the module: two
// of them would write the same files of the cache and of the packages
// (R65). It does not cover the go command at the end of a build: gone run
// may not end for hours. What that one reads is replaced by renames, and
// only when it changes.
//
// The lock file stays beside the cache directory, which gone clean removes.
// A file system without locks, or an unwritable one, does not stop the run.
func (d *driver) withLock(f func() error) error {
	file, err := os.OpenFile(d.cache+".lock", os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return f()
	}
	defer file.Close() // unlocks it
	told := false
	for start := time.Now(); errors.Is(tryLock(file), errLocked); time.Sleep(20 * time.Millisecond) {
		if !told && time.Since(start) > time.Second {
			told = true
			fmt.Fprintf(os.Stderr, "gone: waiting for another gone command in %s\n", d.root)
		}
	}
	return f()
}
