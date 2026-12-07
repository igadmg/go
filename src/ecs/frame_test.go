// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"testing"
	"time"
)

type frameSystem struct {
	System
	run func()
}

func (s *frameSystem) Update(time.Duration) { s.run() }
func (s *frameSystem) Defer()               {}

// PackWorlds, Save and Load refuse to run in a frame (R19, D69).
func TestNoPackSaveLoadInFrame(t *testing.T) {
	var saveErr, loadErr error
	var packPanic any
	sys := &frameSystem{run: func() {
		saveErr = Save(nil)
		loadErr = Load(nil)
		func() {
			defer func() { packPanic = recover() }()
			PackWorlds()
		}()
	}}
	w := MakeWorld()
	w.AddSystem(sys)
	w.Update(time.Millisecond)

	if !errors.Is(saveErr, ErrInFrame) {
		t.Errorf("Save in a frame: %v, want ErrInFrame", saveErr)
	}
	if !errors.Is(loadErr, ErrInFrame) {
		t.Errorf("Load in a frame: %v, want ErrInFrame", loadErr)
	}
	if packPanic == nil {
		t.Error("PackWorlds in a frame did not panic")
	}
	if FrameRunning() {
		t.Error("a frame is still running after Update")
	}

	ran := false
	RunFrame(func() {
		ran = true
		if !FrameRunning() {
			t.Error("RunFrame: no frame is running")
		}
	})
	if !ran || FrameRunning() {
		t.Errorf("RunFrame: ran %v, running after %v", ran, FrameRunning())
	}
}
