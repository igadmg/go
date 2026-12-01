// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"os"
	"testing"
)

// TestMain turns the free delay off: most tests here check the id pool and
// generations, which needs freed ids to come back at once.
// TestDefaultFreeDelay covers the default.
func TestMain(m *testing.M) {
	DefaultFreeDelay = 0
	os.Exit(m.Run())
}
