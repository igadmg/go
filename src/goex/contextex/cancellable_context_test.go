// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package contextex

import (
	"context"
	"testing"
	"time"
)

// run calls f in a goroutine and fails if it does not return in time.
func run(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("function did not return")
	}
}

func TestCancellabeWithTimeout(t *testing.T) {
	calls := 0
	start := time.Now()
	run(t, CancellabeWithTimeout(context.Background(), 20*time.Millisecond, func(context.Context) bool {
		calls++
		time.Sleep(time.Millisecond) // shorter than the timeout
		return true
	}))
	if calls < 2 {
		t.Errorf("fn called %d times, want several", calls)
	}
	if d := time.Since(start); d < 20*time.Millisecond {
		t.Errorf("returned after %v, before the timeout", d)
	}
}

func TestCancellabeWithTimeoutStops(t *testing.T) {
	calls := 0
	run(t, CancellabeWithTimeout(context.Background(), time.Hour, func(context.Context) bool {
		calls++
		return calls < 3
	}))
	if calls != 3 {
		t.Errorf("fn called %d times, want 3", calls)
	}

	ctx, cancel := context.WithCancel(context.Background())
	calls = 0
	run(t, CancellabeWithTimeout(ctx, time.Hour, func(context.Context) bool {
		calls++
		if calls == 2 {
			cancel()
		}
		return true
	}))
	if calls != 2 {
		t.Errorf("fn called %d times after cancel, want 2", calls)
	}
}

func TestCancellabe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	run(t, Cancellabe(ctx, func(context.Context) bool {
		calls++
		if calls == 3 {
			cancel()
		}
		return true
	}))
	if calls != 3 {
		t.Errorf("fn called %d times, want 3", calls)
	}
}

func TestCancelContext(t *testing.T) {
	var c CancelContext
	c.Prime(context.Background())
	fired := make(chan struct{})
	c.AfterFunc(func() { close(fired) })

	calls := 0
	run(t, c.Cancellabe(func(context.Context) bool { calls++; return calls < 2 }))
	run(t, c.CancellabeWithTimeout(time.Hour, func(context.Context) bool { return false }))

	c2 := c.Cancel()
	if c.Err() == nil || c2.Err() == nil {
		t.Fatal("context not canceled")
	}
	select {
	case <-fired:
	case <-time.After(10 * time.Second):
		t.Fatal("AfterFunc did not run")
	}
	c2.Cancel() // no-op on an already canceled copy
}
