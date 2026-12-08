// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"testing"
)

// PackWorlds, Save and Load run only in a BetweenFrames window (D77).
func TestSaveLoadOnlyBetweenFrames(t *testing.T) {
	if IsBetweenFrames() {
		t.Fatal("a window is open before the test")
	}
	if err := Save(nil); !errors.Is(err, ErrNotBetweenFrames) {
		t.Errorf("Save outside a window: %v, want ErrNotBetweenFrames", err)
	}
	if err := Load(nil); !errors.Is(err, ErrNotBetweenFrames) {
		t.Errorf("Load outside a window: %v, want ErrNotBetweenFrames", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("PackWorlds outside a window did not panic")
			}
		}()
		PackWorlds()
	}()

	func() {
		defer BetweenFrames()()
		if !IsBetweenFrames() {
			t.Fatal("BetweenFrames: no window is open")
		}
		PackWorlds() // allowed: no panic
	}()
	if IsBetweenFrames() {
		t.Error("the window is still open after its end ran")
	}
}

// Windows nest, and a close function closes its own window once.
func TestBetweenFramesNests(t *testing.T) {
	outer := BetweenFrames()
	inner := BetweenFrames()
	inner()
	inner() // a second call does not close the outer window
	if !IsBetweenFrames() {
		t.Fatal("closing the inner window closed the outer one")
	}
	outer()
	if IsBetweenFrames() {
		t.Error("the window is open after both ends ran")
	}
}
