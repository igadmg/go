// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmd/compile/internal/syntax"
)

// Oracle is the narrow view of types2 information available to generators.
//
// It is deliberately small. Everything that can be learned from syntax (field
// names, tags, source positions, type expressions) must come from the AST, not
// from Oracle. Extend this interface only when a concrete generator needs
// something that is genuinely absent from the syntax tree.
//
// The implementation lives in cmd/compile/internal/noder and is backed by a
// shallow types2 pass (IgnoreFuncBodies). It must never require function body
// information.
type Oracle interface {
	// TypeString returns the source-level type string of expr as resolved by
	// types2. The second result is false if the type is unknown.
	TypeString(expr syntax.Expr) (string, bool)

	// UnderlyingTypeString returns the underlying type of expr. It is used
	// for value components, aliases and embedded fields.
	UnderlyingTypeString(expr syntax.Expr) (string, bool)

	// FuncResultTypes returns the result types of fd as resolved by types2.
	// The current package is unqualified, so the strings are valid in
	// generated code in the same package.
	FuncResultTypes(fd *syntax.FuncDecl) ([]string, bool)
}
