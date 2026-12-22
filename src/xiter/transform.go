// Copyright (c) 2023 DeedleFake (deedles.dev/xiter).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package xiter

import (
	"cmp"
	"iter"
	"slices"

	"xiter/internal/xheap"
)

// Map returns a Seq that yields the values of seq transformed via f.
func Map[T1, T2 any](seq iter.Seq[T1], f func(T1) T2) iter.Seq[T2] {
	return func(yield func(T2) bool) {
		seq(func(v T1) bool {
			return yield(f(v))
		})
	}
}

// Map2 returns a Seq that yields the values of seq2 transformed via f.
func Map2[T1, T2, T3 any](seq iter.Seq[T1], f func(T1) (T2, T3)) iter.Seq2[T2, T3] {
	return func(yield func(T2, T3) bool) {
		seq(func(v T1) bool {
			return yield(f(v))
		})
	}
}

func Seq2A[T1, T2 any](seq iter.Seq2[T1, T2]) iter.Seq[T1] {
	return func(yield func(T1) bool) {
		seq(func(a T1, b T2) bool {
			return yield(a)
		})
	}
}

func Seq2B[T1, T2 any](seq iter.Seq2[T1, T2]) iter.Seq[T2] {
	return func(yield func(T2) bool) {
		seq(func(a T1, b T2) bool {
			return yield(b)
		})
	}
}

// Filter returns a Seq that yields only the values of seq for which
// f(value) returns true.
func Filter[T any](seq iter.Seq[T], f func(T) bool) iter.Seq[T] {
	return func(yield func(T) bool) {
		seq(func(v T) bool {
			if !f(v) {
				return true
			}
			return yield(v)
		})
	}
}

// Filter returns a Seq that yields only the values of seq for which
// f(value) returns true.
func Filter2[T1, T2 any](seq iter.Seq2[T1, T2], f func(T1, T2) bool) iter.Seq2[T1, T2] {
	return func(yield func(T1, T2) bool) {
		seq(func(v1 T1, v2 T2) bool {
			if !f(v1, v2) {
				return true
			}
			return yield(v1, v2)
		})
	}
}

// Skip returns a Seq that skips over the first n elements of seq and
// then yields the rest normally.
func Skip[T any](seq iter.Seq[T], n int) iter.Seq[T] {
	return func(yield func(T) bool) {
		n := n // per iteration, so the Seq can be iterated again
		seq(func(v T) bool {
			if n > 0 {
				n--
				return true
			}
			return yield(v)
		})
	}
}

// Handle splits seq by calling f for any non-nil errors yielded by
// seq. If f returns false, iteration stops. If an iteration's error
// is nil or f returns true, the other value is yielded by the
// returned Seq.
//
// TODO(iga): This is significantly less useful than it could be. For
// example, there's no way to tell it to skip the yield but continue
// iteration anyways.
func Handle[T any](seq iter.Seq2[T, error], f func(error) bool) iter.Seq[T] {
	return func(yield func(T) bool) {
		seq(func(v T, err error) bool {
			if err != nil {
				return f(err) && yield(v)
			}
			return yield(v)
		})
	}
}

// Limit returns a Seq that yields at most n values from seq.
func Limit[T any](seq iter.Seq[T], n int) iter.Seq[T] {
	return func(yield func(T) bool) {
		n := n // per iteration, so the Seq can be iterated again
		if n <= 0 {
			return
		}
		seq(func(v T) bool {
			if !yield(v) {
				return false
			}
			n--
			return n > 0
		})
	}
}

// Concat creates a new Seq that yields the values of each of the
// provided Seqs in turn.
func Concat[T any](seqs ...iter.Seq[T]) iter.Seq[T] {
	return Flatten(slices.Values(seqs))
}

// Flatten yields all of the elements of each Seq yielded from seq in
// turn.
func Flatten[T any](seq iter.Seq[iter.Seq[T]]) iter.Seq[T] {
	return func(yield func(T) bool) {
		seq(func(s iter.Seq[T]) bool {
			cont := true
			s(func(v T) bool {
				cont = yield(v)
				return cont
			})
			return cont
		})
	}
}

// Zipped holds values from an iteration of a Seq returned by [Zip].
type Zipped[T1, T2 any] struct {
	V1  T1
	OK1 bool

	V2  T2
	OK2 bool
}

// Zip returns a new Seq that yields the values of seq1 and seq2
// simultaneously.
func Zip[T1, T2 any](seq1 iter.Seq[T1], seq2 iter.Seq[T2]) iter.Seq[Zipped[T1, T2]] {
	return func(yield func(Zipped[T1, T2]) bool) {
		p1, stop := iter.Pull(seq1)
		defer stop()
		p2, stop := iter.Pull(seq2)
		defer stop()

		for {
			var val Zipped[T1, T2]
			val.V1, val.OK1 = p1()
			val.V2, val.OK2 = p2()
			if (!val.OK1 && !val.OK2) || !yield(val) {
				return
			}
		}
	}
}

// Glue function Zips sequence witha a slice - does not use goroutines for that.
func Glue[T1, T2 any](seq iter.Seq[T1], slice []T2) iter.Seq[Zipped[T1, T2]] {
	return func(yield func(Zipped[T1, T2]) bool) {
		i := 0
		mi := len(slice)
		for x := range seq {
			if i < mi {
				if !yield(Zipped[T1, T2]{
					V1: x, OK1: true,
					V2: slice[i], OK2: true,
				}) {
					return
				}
			} else {
				if !yield(Zipped[T1, T2]{
					V1: x, OK1: true,
					OK2: false,
				}) {
					return
				}
			}
			i++
		}

		for i < mi {
			if !yield(Zipped[T1, T2]{
				OK1: false,
				V2:  slice[i], OK2: true,
			}) {
				return
			}
			i++
		}
	}
}

// LeftJoin function Left Joins sequence with a slice - does not use goroutines for that.
func LeftJoin[T1, T2 any](seq iter.Seq[T1], slice []T2) iter.Seq[Zipped[T1, T2]] {
	return func(yield func(Zipped[T1, T2]) bool) {
		i := 0
		mi := len(slice)
		for x := range seq {
			if i < mi {
				if !yield(Zipped[T1, T2]{
					V1: x, OK1: true,
					V2: slice[i], OK2: true,
				}) {
					return
				}
			} else {
				if !yield(Zipped[T1, T2]{
					V1: x, OK1: true,
					OK2: false,
				}) {
					return
				}
			}
			i++
		}
	}
}

// Merge returns a sequence that yields values from the ordered
// sequences seq1 and seq2 one at a time to produce a new ordered
// sequence made up of all of the elements of both seq1 and seq2.
func Merge[T cmp.Ordered](seq1, seq2 iter.Seq[T]) iter.Seq[T] {
	return MergeFunc(seq1, seq2, cmp.Compare)
}

// MergeFunc is like [Merge], but uses a custom comparison function
// for determining the order of values.
func MergeFunc[T any](seq1, seq2 iter.Seq[T], compare func(T, T) int) iter.Seq[T] {
	return func(yield func(T) bool) {
		p1, stop := iter.Pull(seq1)
		defer stop()
		p2, stop := iter.Pull(seq2)
		defer stop()

		v1, ok1 := p1()
		v2, ok2 := p2()
		for ok1 || ok2 {
			var c int
			if ok1 && ok2 {
				c = compare(v1, v2)
			}

			switch {
			case !ok2 || c < 0:
				if !yield(v1) {
					return
				}
				v1, ok1 = p1()
			case !ok1 || c > 0:
				if !yield(v2) {
					return
				}
				v2, ok2 = p2()
			default:
				if !yield(v1) || !yield(v2) {
					return
				}
				v1, ok1 = p1()
				v2, ok2 = p2()
			}
		}
	}
}

// Windows returns a slice over successive overlapping portions of
// size n of the values yielded by seq. In other words,
//
//	Windows(Generate(0, 1), 3)
//
// will yield
//
//	[0, 1, 2]
//	[1, 2, 3]
//	[2, 3, 4]
//
// and so on. The slice yielded is reused from one iteration to the
// next, so it should not be held onto after each iteration has ended.
// [Map] and [slices.Clone] may come in handy for dealing with
// situations where this is necessary.
//
// If n is 0, the yielded slices are empty, one for every value of seq.
func Windows[T any](seq iter.Seq[T], n int) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		win := make([]T, 0, n)

		seq(func(v T) bool {
			if n == 0 {
				return yield(win)
			}
			if len(win) < n-1 {
				win = append(win, v)
				return true
			}
			if len(win) < n {
				win = append(win, v)
				return yield(win)
			}

			copy(win, win[1:])
			win[len(win)-1] = v
			return yield(win)
		})
		if len(win) < n {
			yield(win)
		}
	}
}

// Chunks works just like [Windows] except that the yielded slices of
// elements do not overlap. In other words,
//
//	Chunks(Generate(0, 1), 3)
//
// will yield
//
//	[0, 1, 2]
//	[3, 4, 5]
//	[6, 7, 8]
//
// Like with Windows, the slice is reused between iterations.
func Chunks[T any](seq iter.Seq[T], n int) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		win := make([]T, 0, n)

		seq(func(v T) bool {
			if len(win) == n {
				clear(win)
				win = win[:0]
			}

			if len(win) < n-1 {
				win = append(win, v)
				return true
			}
			if len(win) < n {
				win = append(win, v)
				return yield(win)
			}

			// This should only be reachable if n is 0, so just yield a
			// bunch of empty slices because why not?
			return yield(win)
		})
		if len(win) < n {
			yield(win)
		}
	}
}

// ChunksFunc is like [Chunks], except chunk boundaries are determined
// by calling chunker on successive elements. When the return value of
// the function changes from the previous call, a new chunk is started.
//
// Like with Chunks, the slice is reused between iterations.
func ChunksFunc[T any, C comparable](seq iter.Seq[T], chunker func(T) C) iter.Seq[[]T] {
	return func(yield func([]T) bool) {
		next, stop := iter.Pull(seq)
		defer stop()

		cur, ok := next()
		if !ok {
			return
		}
		prev := chunker(cur)
		win := []T{cur}

		for {
			cur, ok := next()
			if !ok {
				if len(win) != 0 {
					yield(win)
				}
				return
			}

			check := chunker(cur)
			if check == prev {
				win = append(win, cur)
				continue
			}

			if !yield(slices.Clip(win)) {
				return
			}
			clear(win)
			win = win[:1]
			win[0] = cur

			prev = check
		}
	}
}

// Split returns a SplitSeq which yields the values of seq for which
// f(value) is true to its first yield function and the rest to its
// second.
func Split[T any](seq iter.Seq[T], f func(T) bool) SplitSeq[T, T] {
	return func(true, false func(T) bool) {
		seq(func(v T) bool {
			y := false
			if f(v) {
				y = true
			}
			return y(v)
		})
	}
}

// Split2 transforms a Seq2 into a SplitSeq. Every iteration of the
// Seq2 yields both values via the SplitSeq.
func Split2[T1, T2 any](seq iter.Seq2[T1, T2]) SplitSeq[T1, T2] {
	return func(y1 func(T1) bool, y2 func(T2) bool) {
		seq(func(v1 T1, v2 T2) bool {
			return y1(v1) && y2(v2)
		})
	}
}

// Cache returns a Seq that can be iterated more than once. On the
// first complete iteration, it yields the values from seq and caches
// them. On subsequent iterations, it yields the cached values from
// that iteration. An iteration that is stopped early is not cached,
// so the next iteration reads seq again.
func Cache[T any](seq iter.Seq[T]) iter.Seq[T] {
	var cache []T
	cached := false
	return func(yield func(T) bool) {
		if cached {
			slices.Values(cache)(yield)
			return
		}

		var vals []T
		complete := true
		seq(func(v T) bool {
			vals = append(vals, v)
			if !yield(v) {
				complete = false
				return false
			}
			return true
		})
		if complete {
			cache, cached = vals, true
		}
	}
}

// Enumerate returns a Seq2 that counts the number of iterations of
// seq as it yields elements from it, starting at 0.
func Enumerate[T any](seq iter.Seq[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		i := -1
		seq(func(v T) bool {
			i++
			return yield(i, v)
		})
	}
}

// Link returns a Seq2 that links fn result to element of
// seq as it yields elements from it.
func Link[T, T2 any](seq iter.Seq[T], fn func(t T) T2) iter.Seq2[T, T2] {
	return func(yield func(T, T2) bool) {
		seq(func(v T) bool {
			return yield(v, fn(v))
		})
	}
}

// Or yields all of the values from the first Seq which yields at
// least one value and then stops.
func Or[T any](seqs ...iter.Seq[T]) iter.Seq[T] {
	ss := Filter(slices.Values(seqs), func(s iter.Seq[T]) bool { return s != nil })
	return func(yield func(T) bool) {
		ss(func(seq iter.Seq[T]) bool {
			cont := true
			seq(func(v T) bool {
				cont = false
				return yield(v)
			})
			return cont
		})
	}
}

// Dedup returns an iterator that only yields each unique element from
// seq once. Note that to do this, it stores a set of all elements
// that have been seen, so this iterator can use a large amount of
// memory if seq yields a very large number of unique elements.
func Dedup[T comparable](seq iter.Seq[T]) iter.Seq[T] {
	return func(yield func(T) bool) {
		found := make(map[T]struct{})
		for v := range seq {
			if _, ok := found[v]; ok {
				continue
			}
			found[v] = struct{}{}
			if !yield(v) {
				return
			}
		}
	}
}

// Uniq returns an iterator that removes consecutive duplicates from
// seq. It is similar to [Dedup], but non-consecutive duplicates are
// not filtered out. Unlike Dedup, it does not store all found values,
// and so does not have the same performance implication that Dedup
// does.
func Uniq[T comparable](seq iter.Seq[T]) iter.Seq[T] {
	return UniqFunc(seq, func(v1, v2 T) bool { return v1 == v2 })
}

// UniqFunc is like [Uniq] but uses the provided comparison function
// to check for duplicates.
func UniqFunc[T comparable](seq iter.Seq[T], eq func(T, T) bool) iter.Seq[T] {
	return func(yield func(T) bool) {
		next, stop := iter.Pull(seq)
		defer stop()

		cur, ok := next()
		if !ok || !yield(cur) {
			return
		}

		for {
			v, ok := next()
			if !ok {
				return
			}
			if eq(v, cur) {
				continue
			}

			if !yield(v) {
				return
			}
			cur = v
		}
	}
}

// Sorted collects the entirety of seq and then returns a one-time use
// iterator which yields the elements of seq in a sorted order.
func Sorted[T cmp.Ordered](seq iter.Seq[T]) iter.Seq[T] {
	s := slices.Collect(seq)
	xheap.Init(s)

	return func(yield func(T) bool) {
		for len(s) > 0 {
			var v T
			v, s = xheap.Pop(s)
			if !yield(v) {
				return
			}
		}
	}
}

// SortedFunc collects the entirety of seq and then returns a one-time
// use iterator which yields the elements of seq in a sorted order
// determined by the provided comparison function.
func SortedFunc[T any](seq iter.Seq[T], compare func(T, T) int) iter.Seq[T] {
	s := slices.Collect(seq)
	xheap.InitFunc(s, compare)

	return func(yield func(T) bool) {
		for len(s) > 0 {
			var v T
			v, s = xheap.PopFunc(s, compare)
			if !yield(v) {
				return
			}
		}
	}
}

// casts sequence of one type to the sequence of the other type
// works only on sequences of interfaces.
func Cast[T any, E any](x iter.Seq[E]) iter.Seq[T] {
	return func(yield func(T) bool) {
		for i := range x {
			if it, ok := (any)(i).(T); ok {
				if !yield(it) {
					return
				}
			}
		}
	}
}

// casts sequence of one type to the sequence of the other type
// works only on sequences of interfaces.
func Cast2[T any, N any, E any](x iter.Seq2[N, E]) iter.Seq2[N, T] {
	return func(yield func(N, T) bool) {
		for n, i := range x {
			if it, ok := (any)(i).(T); ok {
				if !yield(n, it) {
					return
				}
			}
		}
	}
}

// casts sequence of one type to the sequence of the other type
// works only on sequences of interfaces.
func CastKV[K comparable, V any, N any, E any](x iter.Seq2[N, E]) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for n, i := range x {
			if nk, ok := (any)(n).(K); ok {
				if iv, ok := (any)(i).(V); ok {
					if !yield(nk, iv) {
						return
					}
				}
			}
		}
	}
}
