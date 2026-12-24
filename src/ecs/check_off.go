// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !ecscheck

package ecs

// checkTasks is whether what a task does is checked against what it said it
// uses: in a build with -tags ecscheck (see check_on.go, D123). The checks are
// behind this constant, so an ordinary build has no trace of them.
const checkTasks = false

func (t *Task) call() { t.fn() }

func (s *BaseStorage) checkUse()  {}
func (s *BaseStorage) checkMake() {}
