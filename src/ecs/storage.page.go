// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"goex/unsafeex"
)

type cacheLinePad struct {
	_ [64]byte
}

var CacheLinePadSize = int(unsafeex.Sizeof[cacheLinePad]())
var MinPageSize = CacheLinePadSize
var MinPerPage = 4

type Page struct {
	page_size int
}

func MakePage(page_size int) Page {
	return Page{
		page_size: page_size,
	}
}

func (p Page) PageIndex(index int, sizeof_t int) {
	num := CacheLinePadSize / sizeof_t
	if num == 0 {

	} else {
		//gm.LCM()
	}
}
