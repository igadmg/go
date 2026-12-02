package deque

import (
	"iter"
	"math/bits"
	"slices"

	"goex/cache"
	"goex/unsafeex"
)

// Of is a deque of T kept in pages of 1<<shift items. The page length is a
// power of two so that Item splits an index with a shift and a mask instead
// of a division by a run-time value.
type Of[T any] struct {
	shift             uint8 // log2 of items per page; a zero Of has one
	pages             [][]T
	first_page_offset int // offset f first page data when making PopFront it increases
}

// Make returns a deque whose pages take at most page_size bytes: the
// number of items per page is page_size/sizeof(T) rounded down to a power
// of two, and at least one.
func Make[T any](page_size int) Of[T] {
	items := max(1, page_size)
	if tsizeof := int(unsafeex.Sizeof[T]()); tsizeof != 0 {
		items = max(1, page_size/tsizeof)
	}
	return MakeItems[T](items)
}

// MakeItems returns a deque with items per page rounded down to a power
// of two, and at least one.
func MakeItems[T any](items int) Of[T] {
	return Of[T]{shift: uint8(bits.Len(uint(max(1, items))) - 1)}
}

func MakePerfect[T any]() Of[T] {
	return Make[T](cache.PerfectPageSize[T]())
}

// The deque stores its items in pages of perPage items. Every page but
// the last one is full, and the first first_page_offset items of the
// first page have already been removed by PopFront. Slots beyond the
// length of a page are always zero, so pages can be extended in place.

// perPage returns the number of items per page, a power of two.
func (d Of[T]) perPage() int {
	return 1 << d.shift
}

// PerPage returns the number of items per page, a power of two.
func (d Of[T]) PerPage() int {
	return d.perPage()
}

func (d Of[T]) firstPage() []T {
	if len(d.pages) == 0 {
		return nil
	}

	return d.pages[0]
}

func (d Of[T]) lastPage() []T {
	if len(d.pages) == 0 {
		return nil
	}

	return d.pages[len(d.pages)-1]
}

func (d Of[T]) makePage() []T {
	return make([]T, 0, d.perPage())
}

// addPage appends a page of length n, reusing a page left in the
// backing array of d.pages by Clear or Pop if there is one.
func (d *Of[T]) addPage(n int) {
	if l := len(d.pages); l < cap(d.pages) {
		if p := d.pages[:l+1][l]; cap(p) >= d.perPage() {
			d.pages = append(d.pages, p[:n])
			return
		}
	}
	d.pages = append(d.pages, d.makePage()[:n])
}

// physLen returns the number of slots in use, including the ones
// removed by PopFront from the first page.
func (d Of[T]) physLen() int {
	if len(d.pages) == 0 {
		return 0
	}
	return (len(d.pages)-1)*d.perPage() + len(d.lastPage())
}

func (d Of[T]) Each() iter.Seq[T] {
	return func(yield func(T) bool) {
		for pi, page := range d.pages {
			if pi == 0 {
				page = page[min(d.first_page_offset, len(page)):]
			}
			for _, i := range page {
				if !yield(i) {
					return
				}
			}
		}
	}
}

func (d Of[T]) Empty() bool {
	return d.Len() == 0
}

func (d Of[T]) Len() int {
	return max(0, d.physLen()-d.first_page_offset)
}

func (d *Of[T]) Clear(capacity ...int) {
	keep := 0
	if len(capacity) > 0 {
		// Keep enough pages for capacity items for reuse by later
		// pushes; they stay in the backing array of d.pages.
		pp := d.perPage()
		keep = min(len(d.pages), (max(0, capacity[0])+pp-1)/pp)
	}

	for i := range d.pages {
		if i < keep {
			p := d.pages[i]
			clear(p[:cap(p)])
			d.pages[i] = p[0:0]
		} else {
			d.pages[i] = nil
		}
	}
	d.pages = d.pages[0:0]
	d.first_page_offset = 0
}

// Item returns a pointer to the item at index, counting from the front,
// or nil if index is out of range.
//
// The bounds check works on the page slice directly instead of calling Len:
// Len recomputes physLen, and generated entity accessors call Item once per
// component (four times per entity in the 10k benchmark), which made every
// query and update several times slower.
func (d Of[T]) Item(index int) *T {
	if index < 0 {
		return nil
	}

	i := index + d.first_page_offset
	pi := i >> d.shift
	if pi >= len(d.pages) {
		return nil
	}
	if off := i & (d.perPage() - 1); off < len(d.pages[pi]) {
		return &d.pages[pi][off]
	}
	return nil
}

func (d Of[T]) Last() *T {
	if d.Len() == 0 {
		return nil
	}

	lp := d.lastPage()
	return &lp[len(lp)-1]
}

// Reserve makes sure the deque holds at least capacity items; new items
// are zero.
func (d Of[T]) Reserve(capacity int) Of[T] {
	pp := d.perPage()
	need := capacity + d.first_page_offset
	for have := d.physLen(); have < need; have = d.physLen() {
		if len(d.pages) == 0 || len(d.lastPage()) == pp {
			d.addPage(0)
		}
		li := len(d.pages) - 1
		lp := d.pages[li]
		d.pages[li] = lp[:min(pp, len(lp)+need-have)]
	}
	return d
}

/*
func (d Of[T]) ReserveBlock(size int) Of[T] {
	page_index := capacity / d.items_per_page
	item_index := capacity % d.items_per_page
	if item_index != 0 {
		page_index++
	}

	if len(d.pages) < page_index {
		d.pages = slices.Grow(d.pages, page_index)
		for i := len(d.pages); i < page_index-1; i++ {
			d.pages = append(d.pages, d.makePage()[0:d.items_per_page])
		}
		if item_index == 0 {
			d.pages = append(d.pages, d.makePage()[0:d.items_per_page])
		} else {
			d.pages = append(d.pages, d.makePage()[0:min(d.items_per_page, item_index)])
		}
	}

	last_index := capacity - 1
	page_index = last_index / d.items_per_page
	item_index = last_index % d.items_per_page

	page := d.pages[page_index]
	d.pages[page_index] = page[0:max(len(page), item_index+1)]
	return d
}
*/

func (d Of[T]) Append(v T) Of[T] {
	if len(d.pages) == 0 || len(d.lastPage()) >= d.perPage() {
		d.addPage(0)
	}
	d.pages[len(d.pages)-1] = append(d.pages[len(d.pages)-1], v)
	return d
}

func (d Of[T]) RemoveSwapback(index int) (Of[T], T) {
	var t T
	dl := d.Len()

	if index >= dl {
		return d, t
	} else if index == dl-1 {
		t = d.Pop()
	} else {
		t = *d.Item(index)
		*d.Item(index) = d.Pop()
	}

	return d, t
}

func (d *Of[T]) Top() T {
	return *d.Last()
}

func (d *Of[T]) Push(v T) {
	*d = d.Append(v)
}

func (d *Of[T]) Pop() (v T) {
	if d.Len() == 0 {
		return
	}

	li := len(d.pages) - 1
	lastPage := d.pages[li]
	var zero T
	v = lastPage[len(lastPage)-1]
	lastPage[len(lastPage)-1] = zero
	lastPage = lastPage[:len(lastPage)-1]
	if len(lastPage) > 0 {
		d.pages[li] = lastPage
	} else {
		d.pages[li] = lastPage
		d.pages = d.pages[:li]
	}
	if d.Len() == 0 {
		// Only already popped-front slots are left.
		d.Clear(d.perPage())
	}
	return
}

func (d *Of[T]) PopFront() (v T) {
	if d.Len() == 0 {
		return
	}

	firstPage := d.pages[0]
	v = firstPage[d.first_page_offset]

	var et T
	firstPage[d.first_page_offset] = et

	d.first_page_offset++
	if d.first_page_offset == d.perPage() {
		d.pages = slices.Delete(d.pages, 0, 1)
		d.first_page_offset = 0
	} else if d.first_page_offset == len(firstPage) {
		d.first_page_offset = 0
		d.pages[0] = firstPage[0:0]
	}
	return
}
