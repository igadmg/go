package ecs

import ()

var CacheLinePadSize = 64 // conservative cache line/padding size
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
