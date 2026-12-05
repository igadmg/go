package ecs

import "sync"

var (
	mainWorldMu sync.RWMutex
	mainWorld   WorldT
)

// SetMainWorld records the world the engine systems use for automatic storage
// lookup. A generated project world calls it after registration; libraries
// (input, dbg, net, ui) read it through MainWorld.
func SetMainWorld(w WorldT) {
	mainWorldMu.Lock()
	mainWorld = w
	mainWorldMu.Unlock()
}

func MainWorld() WorldT {
	mainWorldMu.RLock()
	defer mainWorldMu.RUnlock()
	return mainWorld
}
