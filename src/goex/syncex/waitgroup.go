package syncex

import (
	"context"
	"sync"
	"time"

	"goex/contextex"
)

// WaitGroupGo runs multiple functions concurrently and calls waitFn when all are done.
func WaitGroupGo(waitFn func(), fn ...func()) {
	if len(fn) == 0 {
		waitFn()
		return
	}

	var wg sync.WaitGroup

	for _, f := range fn {
		wg.Go(f)
	}

	go func() {
		wg.Wait()
		waitFn()
	}()
}

type CancellableWaitGroup struct {
	sync.WaitGroup
	contextex.CancelContext
}

func (g *CancellableWaitGroup) Ctx() context.Context {
	return g.CancelContext
}

func (g *CancellableWaitGroup) Go(fn func(context.Context) bool) {
	g.WaitGroup.Go(g.Cancellabe(fn))
}

func (g *CancellableWaitGroup) GoWithTimeout(timeout time.Duration, fn func(context.Context) bool) {
	g.WaitGroup.Go(g.CancellabeWithTimeout(timeout, fn))
}

// CancelWait cancels the group's context and waits for all functions
// started with Go or GoWithTimeout to return.
func (g *CancellableWaitGroup) CancelWait() {
	// Do not assign the result of Cancel back to g.CancelContext: the
	// running functions read g.Context through g concurrently, so that
	// write would be a data race. Cancel is idempotent, so keeping the
	// cancel func is harmless.
	g.Cancel()
	g.Wait()
}
