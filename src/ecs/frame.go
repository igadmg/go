// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"sync/atomic"
)

// PackWorlds, Save and Load move components and renumber entities. An
// entity value or a component pointer that a running system holds would
// point into a moved page, and an id it holds would name another entity
// (D61, D66). So they run between frames, and refuse to run in one (R19,
// D69).
//
// A frame is World.Update, or RunFrame for a loop that runs its systems
// by itself.
var frames atomic.Int32

// ErrInFrame is returned by Save and Load called while a frame runs.
var ErrInFrame = errors.New("ecs: called while a frame is running; call it between frames")

// FrameRunning reports whether a frame is running now.
func FrameRunning() bool { return frames.Load() > 0 }

// RunFrame runs fn as a frame: PackWorlds, Save and Load refuse to run
// until it returns. World.Update does it itself.
func RunFrame(fn func()) {
	frames.Add(1)
	defer frames.Add(-1)
	fn()
}
