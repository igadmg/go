// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"internal/syscall/windows"
	"os"
	"syscall"
)

// tryLock locks f until it is closed, without waiting.
func tryLock(f *os.File) error {
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	err := windows.LockFileEx(syscall.Handle(f.Fd()), flags, 0, 1, 0, new(syscall.Overlapped))
	if err == windows.ERROR_LOCK_VIOLATION || err == syscall.ERROR_IO_PENDING {
		return errLocked
	}
	return err
}
