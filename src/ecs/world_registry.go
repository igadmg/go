// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"sync"
)

// MaxWorlds is the number of worlds a process may register; RegisterWorld
// panics beyond it. Id reserves four bits for the world (16 values), the
// limit is deliberately lower.
const MaxWorlds = 8

var (
	worldMu     sync.Mutex
	nextWorldID WorldT
	worldByName = map[string]WorldT{}
	worldByID   = map[WorldT]string{}
	worldLive   = map[WorldT]any{} // live instance per world id (D48)
)

// RegisterWorld assigns a stable process-local id to a world name.
// The first world gets id 0, the next one 1, and so on.
func RegisterWorld(name string) WorldT {
	worldMu.Lock()
	defer worldMu.Unlock()

	if id, ok := worldByName[name]; ok {
		return id
	}
	if nextWorldID >= MaxWorlds {
		panic(fmt.Sprintf("ecs: too many worlds (%d max)", MaxWorlds))
	}
	id := nextWorldID
	nextWorldID++
	worldByName[name] = id
	worldByID[id] = name
	return id
}

// ClaimWorld marks w as the live instance of the world id. Every generated
// New<World> calls it before binding its storages.
//
// A second live instance of the same world panics: an Id carries only the
// 4-bit world id, so store-less references (ecs.Ref, refs decoded from a
// save) would resolve to whichever instance registered last (D48). To get
// another world of the same shape, declare a structurally identical world
// under a different name; to replace this one, call its Destroy first.
func ClaimWorld(id WorldT, w any) {
	worldMu.Lock()
	defer worldMu.Unlock()

	if cur, ok := worldLive[id]; ok && cur != nil {
		if name, ok := worldByID[id]; ok {
			panic(fmt.Sprintf("ecs: world %s is already alive: destroy it before creating another instance", name))
		}
		panic(fmt.Sprintf("ecs: world %d is already alive: destroy it before creating another instance", id))
	}
	worldLive[id] = w
}

// ReleaseWorld drops the claim of w and reports whether w was the live
// instance of the world. Destroy calls it; a stale Destroy on an already
// replaced world does nothing.
func ReleaseWorld(id WorldT, w any) bool {
	worldMu.Lock()
	defer worldMu.Unlock()

	if cur, ok := worldLive[id]; !ok || cur != w {
		return false
	}
	delete(worldLive, id)
	CallsOf(id).q.Reset()
	return true
}

// WorldInstance returns the live instance of the world id, if any.
func WorldInstance(id WorldT) any {
	worldMu.Lock()
	defer worldMu.Unlock()
	return worldLive[id]
}

// DestroyAllWorlds destroys every live world instance, for shutdown and
// tests. Worlds that do not implement Destroy are only released.
func DestroyAllWorlds() {
	worldMu.Lock()
	live := make(map[WorldT]any, len(worldLive))
	for id, w := range worldLive {
		live[id] = w
	}
	worldMu.Unlock()

	for id, w := range live {
		if d, ok := w.(interface{ Destroy() }); ok {
			d.Destroy()
			continue
		}
		ReleaseWorld(id, w)
	}
}

// WorldID returns the id assigned to a world name.
func WorldID(name string) (WorldT, bool) {
	worldMu.Lock()
	defer worldMu.Unlock()
	id, ok := worldByName[name]
	return id, ok
}

// WorldName returns the name assigned to a world id.
func WorldName(id WorldT) (string, bool) {
	worldMu.Lock()
	defer worldMu.Unlock()
	name, ok := worldByID[id]
	return name, ok
}
