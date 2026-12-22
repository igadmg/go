// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stringsex

import "testing"

func TestCompactReplace(t *testing.T) {
	for _, tc := range []struct{ in, items, want string }{
		{"", "-", ""},
		{"abc", "-", "abc"},
		{"a-b", "-", "a_b"},
		{"a--b", "-", "a_b"},
		{"a- -b--c", "- ", "a_b_c"},
		{"--a", "-", "_a"},
		{"a--", "-", "a_"},
		{"--", "-", "_"},
		{"я--б", "-", "я_б"},
		{"юяяю--б", "я", "ю_ю--б"},
	} {
		if got := CompactReplace(tc.in, tc.items, '_'); got != tc.want {
			t.Errorf("CompactReplace(%q, %q) = %q, want %q", tc.in, tc.items, got, tc.want)
		}
	}
}
