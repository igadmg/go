// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package assert is a small subset of github.com/stretchr/testify/assert used
// by the gamemath tests. The standard library cannot depend on testify, so the
// ported tests use these helpers instead; the call sites stay unchanged.
package assert

import (
	"fmt"
	"math"
	"reflect"
	"strings"
)

// TestingT is the part of testing.TB the helpers need.
type TestingT interface {
	Errorf(format string, args ...any)
}

func fail(t TestingT, msgAndArgs []any, format string, args ...any) bool {
	msg := fmt.Sprintf(format, args...)
	if len(msgAndArgs) > 0 {
		msg += ": " + fmt.Sprint(msgAndArgs...)
	}
	t.Errorf("%s", msg)
	return false
}

// Equal reports whether expected and actual are deeply equal.
func Equal(t TestingT, expected, actual any, msgAndArgs ...any) bool {
	if reflect.DeepEqual(expected, actual) {
		return true
	}
	return fail(t, msgAndArgs, "not equal:\nexpected: %#v\nactual:   %#v", expected, actual)
}

// NotEqual reports whether expected and actual differ.
func NotEqual(t TestingT, expected, actual any, msgAndArgs ...any) bool {
	if !reflect.DeepEqual(expected, actual) {
		return true
	}
	return fail(t, msgAndArgs, "unexpectedly equal: %#v", actual)
}

// True reports whether value is true.
func True(t TestingT, value bool, msgAndArgs ...any) bool {
	if value {
		return true
	}
	return fail(t, msgAndArgs, "expected true")
}

// False reports whether value is false.
func False(t TestingT, value bool, msgAndArgs ...any) bool {
	if !value {
		return true
	}
	return fail(t, msgAndArgs, "expected false")
}

// NoError reports whether err is nil.
func NoError(t TestingT, err error, msgAndArgs ...any) bool {
	if err == nil {
		return true
	}
	return fail(t, msgAndArgs, "unexpected error: %v", err)
}

// Error reports whether err is not nil.
func Error(t TestingT, err error, msgAndArgs ...any) bool {
	if err != nil {
		return true
	}
	return fail(t, msgAndArgs, "expected an error")
}

// Empty reports whether object is nil or has length zero (or is the zero value
// of a non-collection type).
func Empty(t TestingT, object any, msgAndArgs ...any) bool {
	if object == nil {
		return true
	}
	v := reflect.ValueOf(object)
	switch v.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		if v.Len() == 0 {
			return true
		}
	default:
		if v.IsZero() {
			return true
		}
	}
	return fail(t, msgAndArgs, "expected empty, got %#v", object)
}

// Len reports whether object has the given length.
func Len(t TestingT, object any, length int, msgAndArgs ...any) bool {
	if object == nil {
		return fail(t, msgAndArgs, "expected length %d, got nil", length)
	}
	v := reflect.ValueOf(object)
	switch v.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		if v.Len() == length {
			return true
		}
		return fail(t, msgAndArgs, "expected length %d, got %d", length, v.Len())
	}
	return fail(t, msgAndArgs, "len of %T", object)
}

// Contains reports whether s contains contains: a substring, a key, or an
// element of a slice or array.
func Contains(t TestingT, s, contains any, msgAndArgs ...any) bool {
	v := reflect.ValueOf(s)
	switch v.Kind() {
	case reflect.String:
		if strings.Contains(v.String(), fmt.Sprint(contains)) {
			return true
		}
	case reflect.Map:
		key := reflect.ValueOf(contains)
		if key.IsValid() && key.Type().AssignableTo(v.Type().Key()) && v.MapIndex(key).IsValid() {
			return true
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if reflect.DeepEqual(v.Index(i).Interface(), contains) {
				return true
			}
		}
	}
	return fail(t, msgAndArgs, "%#v does not contain %#v", s, contains)
}

func number(v any) (float64, bool) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

// InDelta reports whether expected and actual differ by at most delta.
func InDelta(t TestingT, expected, actual any, delta float64, msgAndArgs ...any) bool {
	e, ok1 := number(expected)
	a, ok2 := number(actual)
	if !ok1 || !ok2 {
		return fail(t, msgAndArgs, "InDelta on non-numeric %T and %T", expected, actual)
	}
	if math.IsNaN(e) && math.IsNaN(a) {
		return true
	}
	if math.Abs(e-a) <= delta {
		return true
	}
	return fail(t, msgAndArgs, "not within delta %v:\nexpected: %v\nactual:   %v", delta, expected, actual)
}

// ElementsMatch reports whether listA and listB contain the same elements in
// any order.
func ElementsMatch(t TestingT, listA, listB any, msgAndArgs ...any) bool {
	a, b := reflect.ValueOf(listA), reflect.ValueOf(listB)
	if !isList(a) || !isList(b) {
		return fail(t, msgAndArgs, "ElementsMatch on %T and %T", listA, listB)
	}
	if a.Len() != b.Len() {
		return fail(t, msgAndArgs, "different lengths: %d and %d", a.Len(), b.Len())
	}
	used := make([]bool, b.Len())
	for i := 0; i < a.Len(); i++ {
		found := false
		for j := 0; j < b.Len(); j++ {
			if !used[j] && reflect.DeepEqual(a.Index(i).Interface(), b.Index(j).Interface()) {
				used[j] = true
				found = true
				break
			}
		}
		if !found {
			return fail(t, msgAndArgs, "%#v is missing from %#v", a.Index(i).Interface(), listB)
		}
	}
	return true
}

func isList(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	return v.Kind() == reflect.Slice || v.Kind() == reflect.Array
}

// NotPanics reports whether f does not panic.
func NotPanics(t TestingT, f func(), msgAndArgs ...any) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			ok = fail(t, msgAndArgs, "panicked: %v", r)
		}
	}()
	f()
	return true
}

// LessOrEqual reports whether e is less than or equal to a.
func LessOrEqual(t TestingT, e, a any, msgAndArgs ...any) bool {
	ev, ok1 := number(e)
	av, ok2 := number(a)
	if !ok1 || !ok2 {
		return fail(t, msgAndArgs, "LessOrEqual on non-numeric %T and %T", e, a)
	}
	if ev <= av {
		return true
	}
	return fail(t, msgAndArgs, "%v is not <= %v", e, a)
}

// Greater reports whether e is greater than a.
func Greater(t TestingT, e, a any, msgAndArgs ...any) bool {
	ev, ok1 := number(e)
	av, ok2 := number(a)
	if !ok1 || !ok2 {
		return fail(t, msgAndArgs, "Greater on non-numeric %T and %T", e, a)
	}
	if ev > av {
		return true
	}
	return fail(t, msgAndArgs, "%v is not > %v", e, a)
}

// NotNil reports whether object is not nil.
func NotNil(t TestingT, object any, msgAndArgs ...any) bool {
	if object != nil {
		return true
	}
	return fail(t, msgAndArgs, "expected a non-nil value")
}

// Nil reports whether object is nil.
func Nil(t TestingT, object any, msgAndArgs ...any) bool {
	if object == nil {
		return true
	}
	return fail(t, msgAndArgs, "expected nil, got %#v", object)
}

// Fail reports a failure with the given message.
func Fail(t TestingT, msgAndArgs ...any) bool {
	return fail(t, msgAndArgs, "failed")
}
