package stringsex

import (
	"iter"
	"slices"
	"strings"
	"unicode"
)

func Title(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prev := ' '
	for _, r := range s {
		if unicode.IsLetter(r) && !unicode.IsLetter(prev) {
			r = unicode.ToTitle(r)
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func SplitSeq(str string, sep string) iter.Seq[string] {
	return slices.Values(strings.Split(str, sep))
}

func JoinSeq(x iter.Seq[string], sep string) string {
	return strings.Join(slices.Collect(x), sep)
}

// CompactReplace replaces every run of characters of items in old with one
// replace.
func CompactReplace(old string, items string, replace rune) string {
	var b strings.Builder
	b.Grow(len(old))
	inRun := false
	for _, r := range old {
		found := strings.ContainsRune(items, r)
		if !found {
			b.WriteRune(r)
		} else if !inRun {
			b.WriteRune(replace)
		}
		inRun = found
	}
	return b.String()
}
