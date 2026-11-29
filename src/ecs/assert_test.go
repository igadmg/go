// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"reflect"
	"testing"
)

// The tests were ported from a module that used testify. These small helpers
// keep the assertions readable without adding an external test dependency to
// the standard library.

type assertT struct{}

var assert assertT

type requireT struct{}

var require requireT

func message(args []any) string {
	if len(args) == 0 {
		return ""
	}
	if f, ok := args[0].(string); ok {
		return ": " + fmt.Sprintf(f, args[1:]...)
	}
	return ": " + fmt.Sprint(args...)
}

func (assertT) Equal(t testing.TB, expected, actual any, msg ...any) bool {
	t.Helper()
	if !reflect.DeepEqual(expected, actual) {
		t.Errorf("expected %#v, got %#v%s", expected, actual, message(msg))
		return false
	}
	return true
}

func (requireT) Equal(t testing.TB, expected, actual any, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("expected %#v, got %#v%s", expected, actual, message(msg))
	}
}

func (assertT) True(t testing.TB, value bool, msg ...any) bool {
	t.Helper()
	if !value {
		t.Errorf("expected true%s", message(msg))
		return false
	}
	return true
}

func (requireT) True(t testing.TB, value bool, msg ...any) {
	t.Helper()
	if !value {
		t.Fatalf("expected true%s", message(msg))
	}
}

func (assertT) False(t testing.TB, value bool, msg ...any) bool {
	t.Helper()
	if value {
		t.Errorf("expected false%s", message(msg))
		return false
	}
	return true
}

func (assertT) Len(t testing.TB, value any, want int, msg ...any) bool {
	t.Helper()
	got := reflect.ValueOf(value).Len()
	if got != want {
		t.Errorf("expected len %d, got %d%s", want, got, message(msg))
		return false
	}
	return true
}

func (requireT) Len(t testing.TB, value any, want int, msg ...any) {
	t.Helper()
	got := reflect.ValueOf(value).Len()
	if got != want {
		t.Fatalf("expected len %d, got %d%s", want, got, message(msg))
	}
}

func (assertT) Empty(t testing.TB, value any, msg ...any) bool {
	t.Helper()
	if !reflect.ValueOf(value).IsZero() && reflect.ValueOf(value).Len() != 0 {
		t.Errorf("expected empty value%s", message(msg))
		return false
	}
	return true
}

func (assertT) Zero(t testing.TB, value any, msg ...any) bool {
	t.Helper()
	if !reflect.ValueOf(value).IsZero() {
		t.Errorf("expected zero value, got %#v%s", value, message(msg))
		return false
	}
	return true
}

func (assertT) Contains(t testing.TB, container, item any, msg ...any) bool {
	t.Helper()
	if !contains(container, item) {
		t.Errorf("expected %#v to contain %#v%s", container, item, message(msg))
		return false
	}
	return true
}

func (assertT) NotContains(t testing.TB, container, item any, msg ...any) bool {
	t.Helper()
	if contains(container, item) {
		t.Errorf("expected %#v not to contain %#v%s", container, item, message(msg))
		return false
	}
	return true
}

func (assertT) Same(t testing.TB, expected, actual any, msg ...any) bool {
	t.Helper()
	if reflect.ValueOf(expected).Pointer() != reflect.ValueOf(actual).Pointer() {
		t.Errorf("expected same pointer%s", message(msg))
		return false
	}
	return true
}

func (assertT) NotPanics(t testing.TB, fn func(), msg ...any) bool {
	t.Helper()
	defer func() {
		if recover() != nil {
			t.Errorf("unexpected panic%s", message(msg))
		}
	}()
	fn()
	return true
}

func contains(container, item any) bool {
	v := reflect.ValueOf(container)
	switch v.Kind() {
	case reflect.String:
		return reflect.ValueOf(item).Kind() == reflect.String && containsString(v.String(), reflect.ValueOf(item).String())
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if reflect.DeepEqual(v.Index(i).Interface(), item) {
				return true
			}
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			if reflect.DeepEqual(key.Interface(), item) {
				return true
			}
		}
	}
	return false
}

func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return sub == ""
}
