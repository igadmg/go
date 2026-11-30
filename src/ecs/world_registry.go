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
