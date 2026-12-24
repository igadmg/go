// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ecscheck

package ecs

import (
	"context"
	"runtime/pprof"
	"testing"
)

// The task is known to the goroutines it starts and to nobody after it, and
// labels of the program outlive it.
func TestCurrentTask(t *testing.T) {
	label := func(ctx context.Context) string {
		s, _ := pprof.Label(ctx, "who")
		return s
	}
	pprof.Do(context.Background(), pprof.Labels("who", "test"), func(ctx context.Context) {
		task := MakeTask(0, func() {
			if c := currentTask(); c == nil || c.task.Name() != "outer" || c.List[0].Value != label(ctx) {
				t.Errorf("in the task: %v", c)
			}
			inner := MakeTask(0, func() {
				if c := currentTask(); c.task.Name() != "inner" || len(c.List) != 2 {
					t.Errorf("in the inner task: %v", c)
				}
			}).Named("inner")
			inner.Run()
			done := make(chan *checkedTask)
			go func() { done <- currentTask() }()
			if c := <-done; c == nil || c.task.Name() != "outer" {
				t.Errorf("in a goroutine of the task: %v", c)
			}
		}).Named("outer")
		task.Run()
		if c := currentTask(); c != nil {
			t.Errorf("after the task: %v", c)
		}
	})
}
