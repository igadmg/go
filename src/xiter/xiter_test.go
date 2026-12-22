// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file at the root of the
// GONE source tree.

package xiter

import (
	"cmp"
	"iter"
	"slices"
	"strings"
	"testing"
)

// counted returns a Seq over vals that counts how often it was started.
func counted(n *int, vals ...int) iter.Seq[int] {
	return func(yield func(int) bool) {
		*n++
		for _, v := range vals {
			if !yield(v) {
				return
			}
		}
	}
}

func TestCache(t *testing.T) {
	runs := 0
	c := Cache(counted(&runs, 1, 2, 3))
	for range 3 {
		if got := slices.Collect(c); !slices.Equal(got, []int{1, 2, 3}) {
			t.Fatalf("Cache = %v", got)
		}
	}
	if runs != 1 {
		t.Fatalf("source iterated %d times, want 1", runs)
	}
}

func TestCachePartialFirstPass(t *testing.T) {
	runs := 0
	c := Cache(counted(&runs, 1, 2, 3))
	for v := range c {
		if v == 1 {
			break
		}
	}
	if got := slices.Collect(c); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("Cache after partial first pass = %v, want [1 2 3]", got)
	}
	if got := slices.Collect(c); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("Cache third pass = %v", got)
	}
	if runs != 2 {
		t.Fatalf("source iterated %d times, want 2", runs)
	}

	empty := Cache(counted(&runs))
	if got := slices.Collect(empty); len(got) != 0 {
		t.Fatalf("Cache(empty) = %v", got)
	}
}

// Seqs returned by these functions must yield the same values each time
// they are iterated.
func TestReusable(t *testing.T) {
	tests := []struct {
		name string
		seq  iter.Seq[int]
		want []int
	}{
		{"Generate+Limit", Limit(Generate(1, 2), 3), []int{1, 3, 5}},
		{"Skip", Skip(Of(1, 2, 3, 4), 2), []int{3, 4}},
		{"Limit", Limit(Of(1, 2, 3, 4), 2), []int{1, 2}},
		{"Limit 0", Limit(Of(1, 2, 3), 0), nil},
		{"Limit negative", Limit(Of(1, 2, 3), -1), nil},
		{"Limit longer", Limit(Of(1, 2), 5), []int{1, 2}},
		{"Step", Step(Of(0, 1, 2, 3, 4, 5), 1, 2), []int{1, 3, 5}},
		{"Step shift >= period", Step(Of(0, 1, 2, 3, 4, 5), 2, 2), []int{2, 4}},
		{"Step shift > period", Step(Of(0, 1, 2, 3, 4, 5, 6, 7), 5, 2), []int{5, 7}},
		{"Even", Even(Of(0, 1, 2, 3)), []int{0, 2}},
		{"Odd", Odd(Of(0, 1, 2, 3)), []int{1, 3}},
	}
	for _, tt := range tests {
		for pass := range 2 {
			if got := slices.Collect(tt.seq); !slices.Equal(got, tt.want) {
				t.Errorf("%s pass %d = %v, want %v", tt.name, pass, got, tt.want)
			}
		}
	}

	split := StringSplit("a,b,c", ",")
	for pass := range 2 {
		if got := slices.Collect(split); !slices.Equal(got, []string{"a", "b", "c"}) {
			t.Errorf("StringSplit pass %d = %q", pass, got)
		}
	}
}

func TestStringSplit(t *testing.T) {
	for _, tt := range []struct{ s, sep string }{
		{"a,b,c", ","},
		{"", ","},
		{",a,", ","},
		{"a--b--", "--"},
		{"héllo", ""},
		{"abc", "x"},
	} {
		got := slices.Collect(StringSplit(tt.s, tt.sep))
		if want := strings.Split(tt.s, tt.sep); !slices.Equal(got, want) {
			t.Errorf("StringSplit(%q, %q) = %q, want %q", tt.s, tt.sep, got, want)
		}
	}
}

func TestStringFields(t *testing.T) {
	for _, s := range []string{
		"a b  c",
		"  lead and trail  ",
		"",
		"привет мир",
		"x y　z", // multi-byte separators
		"日本 語",
		"bad\xffutf8 here",
	} {
		got := slices.Collect(StringFields(s))
		if want := strings.Fields(s); !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("StringFields(%q) = %q, want %q", s, got, want)
		}
	}
	isComma := func(r rune) bool { return r == ',' || r == '、' }
	got := slices.Collect(StringFieldsFunc("é,ü、ñ,,", isComma))
	if want := strings.FieldsFunc("é,ü、ñ,,", isComma); !slices.Equal(got, want) {
		t.Errorf("StringFieldsFunc = %q, want %q", got, want)
	}
}

func TestTransforms(t *testing.T) {
	if got := slices.Collect(Map(Of(1, 2, 3), func(v int) int { return v * 2 })); !slices.Equal(got, []int{2, 4, 6}) {
		t.Errorf("Map = %v", got)
	}
	if got := slices.Collect(Filter(Of(1, 2, 3, 4), func(v int) bool { return v%2 == 0 })); !slices.Equal(got, []int{2, 4}) {
		t.Errorf("Filter = %v", got)
	}
	if got := slices.Collect(Concat(Of(1), Of(2, 3))); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("Concat = %v", got)
	}
	if got := slices.Collect(Limit(Concat(Of(1, 2), Of(3, 4)), 3)); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("Limit(Concat) = %v", got)
	}
	if got := slices.Collect(Merge(Of(1, 3, 5), Of(2, 3, 6))); !slices.Equal(got, []int{1, 2, 3, 3, 5, 6}) {
		t.Errorf("Merge = %v", got)
	}
	var wins [][]int
	for w := range Windows(Of(1, 2, 3, 4), 3) {
		wins = append(wins, slices.Clone(w))
	}
	if !slices.EqualFunc(wins, [][]int{{1, 2, 3}, {2, 3, 4}}, slices.Equal) {
		t.Errorf("Windows = %v", wins)
	}
	var chunks [][]int
	for c := range Chunks(Of(1, 2, 3, 4, 5), 2) {
		chunks = append(chunks, slices.Clone(c))
	}
	if !slices.EqualFunc(chunks, [][]int{{1, 2}, {3, 4}, {5}}, slices.Equal) {
		t.Errorf("Chunks = %v", chunks)
	}
	var cf [][]int
	for c := range ChunksFunc(Of(1, 1, 2, 3, 3), func(v int) int { return v }) {
		cf = append(cf, slices.Clone(c))
	}
	if !slices.EqualFunc(cf, [][]int{{1, 1}, {2}, {3, 3}}, slices.Equal) {
		t.Errorf("ChunksFunc = %v", cf)
	}
	evens, odds := Partition(Of(1, 2, 3, 4), func(v int) bool { return v%2 == 0 })
	if !slices.Equal(evens, []int{2, 4}) || !slices.Equal(odds, []int{1, 3}) {
		t.Errorf("Partition = %v, %v", evens, odds)
	}
	if got := slices.Collect(Dedup(Of(1, 2, 1, 3, 2))); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("Dedup = %v", got)
	}
	if got := slices.Collect(Uniq(Of(1, 1, 2, 1, 1))); !slices.Equal(got, []int{1, 2, 1}) {
		t.Errorf("Uniq = %v", got)
	}
	if got := slices.Collect(Sorted(Of(3, 1, 2, 5, 4))); !slices.Equal(got, []int{1, 2, 3, 4, 5}) {
		t.Errorf("Sorted = %v", got)
	}
	if got := slices.Collect(SortedFunc(Of(3, 1, 2), func(a, b int) int { return cmp.Compare(b, a) })); !slices.Equal(got, []int{3, 2, 1}) {
		t.Errorf("SortedFunc = %v", got)
	}
	var idx []int
	for i, v := range Enumerate(Of(5, 6, 7)) {
		if v != 5+i {
			t.Errorf("Enumerate(%d) = %d", i, v)
		}
		idx = append(idx, i)
	}
	if !slices.Equal(idx, []int{0, 1, 2}) {
		t.Errorf("Enumerate indexes = %v", idx)
	}
	if got := slices.Collect(Or(nil, Of[int](), Of(1, 2), Of(3))); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("Or = %v", got)
	}
	var zipped []Zipped[int, string]
	for z := range Zip(Of(1, 2), Of("a")) {
		zipped = append(zipped, z)
	}
	if len(zipped) != 2 || !zipped[0].OK2 || zipped[1].OK2 || zipped[1].V1 != 2 {
		t.Errorf("Zip = %+v", zipped)
	}
	var glued []Zipped[int, string]
	for z := range Glue(Of(1), []string{"a", "b"}) {
		glued = append(glued, z)
	}
	if len(glued) != 2 || glued[1].OK1 || glued[1].V2 != "b" {
		t.Errorf("Glue = %+v", glued)
	}
}

func TestSinks(t *testing.T) {
	if got := Sum(Of(1, 2, 3)); got != 6 {
		t.Errorf("Sum = %d", got)
	}
	if got := Product(Of(2, 3, 4)); got != 24 {
		t.Errorf("Product = %d", got)
	}
	if got := Min(Of(3, 1, 2)); got != 1 {
		t.Errorf("Min = %d", got)
	}
	if got := Max(Of(3, -1, 2)); got != 3 {
		t.Errorf("Max = %d", got)
	}
	if v, ok := Find(Of(1, 2, 3), func(v int) bool { return v > 1 }); v != 2 || !ok {
		t.Errorf("Find = %d, %v", v, ok)
	}
	if !Contains(Of(1, 2), 2) || Contains(Of(1, 2), 3) {
		t.Errorf("Contains")
	}
	if !All(Of(2, 4), func(v int) bool { return v%2 == 0 }) || Any(Of(1, 3), func(v int) bool { return v%2 == 0 }) {
		t.Errorf("All/Any")
	}
	if !IsEmpty(Of[int]()) || IsEmpty(Of(1)) {
		t.Errorf("IsEmpty")
	}
	if !IsSorted(Of(1, 2, 2, 3)) || IsSorted(Of(2, 1)) {
		t.Errorf("IsSorted")
	}
	if !Equal(Of(1, 2), Of(1, 2)) || Equal(Of(1, 2), Of(1)) {
		t.Errorf("Equal")
	}
	if v, ok := Drain(Of(1, 2, 3)); v != 3 || !ok {
		t.Errorf("Drain = %d, %v", v, ok)
	}
	if got := StringJoin(Of("a", "b", "c"), "-"); got != "a-b-c" {
		t.Errorf("StringJoin = %q", got)
	}
	if got := CollectSize(Of(1, 2), 10); !slices.Equal(got, []int{1, 2}) || cap(got) != 10 {
		t.Errorf("CollectSize = %v (cap %d)", got, cap(got))
	}
	m := map[int]string{}
	for k, v := range FromPair(ToPair(Link(Of(1, 2), func(v int) string { return strings.Repeat("x", v) }))) {
		m[k] = v
	}
	if m[1] != "x" || m[2] != "xx" {
		t.Errorf("Link/ToPair/FromPair = %v", m)
	}
}

func TestReaders(t *testing.T) {
	var got []rune
	for r, err := range ReadRunes(strings.NewReader("hé")) {
		if err != nil {
			break
		}
		got = append(got, r)
	}
	if string(got) != "hé" {
		t.Errorf("ReadRunes = %q", string(got))
	}

	r := strings.NewReader("abc")
	for b, err := range ScanBytes(r) {
		if err != nil || b == 'b' {
			break
		}
	}
	rest, _ := r.ReadByte()
	if rest != 'b' {
		t.Errorf("ScanBytes did not unread: next byte %q, want 'b'", rest)
	}
}

func TestCoroutinePush(t *testing.T) {
	yield, stop := Push(func(seq iter.Seq[int]) int {
		return Sum(seq)
	})
	for i := 1; i <= 4; i++ {
		if !yield(i) {
			t.Fatalf("yield(%d) = false", i)
		}
	}
	if got := stop(); got != 10 {
		t.Fatalf("Push sum = %d, want 10", got)
	}
}

// A window of no elements: one per value, as Chunks does.
func TestWindowsZero(t *testing.T) {
	for name, fn := range map[string]func(iter.Seq[int], int) iter.Seq[[]int]{
		"Windows": Windows[int], "Chunks": Chunks[int],
	} {
		n := 0
		for w := range fn(Of(1, 2, 3), 0) {
			if len(w) != 0 {
				t.Errorf("%s(0) yields %v", name, w)
			}
			n++
		}
		if n != 3 {
			t.Errorf("%s(0) yields %d slices, want 3", name, n)
		}
		for range fn(Of(1, 2, 3), 0) {
			break
		}
	}
}
