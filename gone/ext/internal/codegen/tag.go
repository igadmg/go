// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import (
	"fmt"
	"strings"
)

// LookupTag returns the value of key in the struct tag. Unlike
// reflect.StructTag it accepts a value of several lines, which gog tags with
// maps have. A tag that is not a list of key:"value" pairs, but has key in
// it, is an error.
func LookupTag(tag, key string) (value string, ok bool, err error) {
	rest := tag
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if rest == "" {
			return "", false, nil
		}
		i := 0
		for i < len(rest) && rest[i] > ' ' && rest[i] != ':' && rest[i] != '"' && rest[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(rest) || rest[i] != ':' || rest[i+1] != '"' {
			break
		}
		name := rest[:i]
		v, n := QuotedValue(rest[i+1:])
		if n < 0 {
			break
		}
		if name == key {
			return v, true, nil
		}
		rest = rest[i+1+n:]
	}
	if strings.Contains(rest, key+":") {
		return "", false, fmt.Errorf("struct tag is not a list of key:\"value\" pairs at %q", rest)
	}
	return "", false, nil
}

// QuotedValue returns the value of the quoted string that s starts with and
// the length of the string, or -1 if it does not end. \" and \\ are escapes,
// any other backslash stays.
func QuotedValue(s string) (value string, n int) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '"':
			return b.String(), i + 1
		case s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
		}
		b.WriteByte(s[i])
	}
	return "", -1
}
