// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

type Query struct {
	Id Id
}

func (a Query) IsNil() bool {
	return a.Id.IsNull()
}

func (a Query) GetId() Id {
	return a.Id
}
