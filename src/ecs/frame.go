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
// (D61, D66). So they run only between frames (D77).
//
// "Between frames" is not detected, it is granted: the game engine runs an
// end-of-frame step on its game-loop goroutine, after every system of the
// frame has returned, and opens the window there:
//
//	defer ecs.BetweenFrames()()
//
// Save, Load and PackWorlds run only while a window is open; outside one
// Save and Load return ErrNotBetweenFrames and PackWorlds panics. A save
// or load the game asks for during a frame is scheduled on the end of the
// frame, not called in place.
//
// The window is a permission, not a lock: nothing stops another goroutine
// from running systems while it is open. The engine opens it only where no
// system runs, and Save, Load and PackWorlds are called on that goroutine.
var betweenFrames atomic.Int32

// ErrNotBetweenFrames is returned by Save and Load called outside a
// BetweenFrames window.
var ErrNotBetweenFrames = errors.New("ecs: Save and Load run only between frames; schedule them on the end of the frame (ecs.BetweenFrames)")

// BetweenFrames opens a window in which PackWorlds, Save and Load may run,
// and returns the function that closes it:
//
//	defer ecs.BetweenFrames()()
//
// Windows nest; the close function closes its own window once, however
// many times it is called.
func BetweenFrames() (end func()) {
	betweenFrames.Add(1)
	var closed atomic.Bool
	return func() {
		if closed.CompareAndSwap(false, true) {
			betweenFrames.Add(-1)
		}
	}
}

// IsBetweenFrames reports whether a BetweenFrames window is open.
func IsBetweenFrames() bool { return betweenFrames.Load() > 0 }
