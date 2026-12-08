// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"ecs"
	"os"
	"testing"
)

// TestMain runs the tests in a BetweenFrames window: they call Save, Load
// and PackWorlds directly, as a game does from its end-of-frame step
// (D77). The ecs package tests the refusal outside a window.
func TestMain(m *testing.M) {
	end := ecs.BetweenFrames()
	code := m.Run()
	end()
	os.Exit(code)
}
