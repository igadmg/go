// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import (
	"errors"
	"fmt"
	"go/token"
)

// posError is an error about the source at pos.
type posError struct {
	pos token.Pos
	msg string
}

func (e *posError) Error() string { return e.msg }

// Errorf returns an error about the source at pos, or at the position of an
// error among args.
func Errorf(pos token.Pos, format string, args ...any) error {
	for _, a := range args {
		var at *posError
		if err, ok := a.(error); ok && errors.As(err, &at) {
			pos = at.pos
		}
	}
	return &posError{pos, fmt.Errorf(format, args...).Error()}
}

// PackageError returns err of a generator for the package path, with the
// position it is about.
func PackageError(path string, fset *token.FileSet, err error) error {
	var at *posError
	if fset != nil && errors.As(err, &at) && at.pos.IsValid() {
		return fmt.Errorf("%s: %s: %w", path, fset.Position(at.pos), err)
	}
	return fmt.Errorf("%s: %w", path, err)
}
