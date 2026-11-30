// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

type block struct {
	start  int // virtual start index.  Ex 105
	length int // virtual length
	shift  int // total previous blocks length
}

func (b block) contain(i int) bool {
	return b.start <= i && i <= b.end()
}

func (b block) end() int {
	return b.start + b.length - 1
}
