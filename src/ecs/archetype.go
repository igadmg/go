// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

type ArchetypeI[T any] interface {
	Allocate() T
}

type Archetype struct {
	Id Id
}

func (a Archetype) GetId() Id {
	return a.Id
}
