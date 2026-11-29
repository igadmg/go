// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gone implements the GONE front-end of the compiler.
//
// GONE is a strict superset of Go: every valid Go program is still valid and
// compiles to the same code. On top of that, the front-end understands a small
// set of declaration forms (entity, component, query) and runs code generators
// on the syntax tree that the compiler has already parsed.
//
// The package is deliberately split from the compiler plumbing:
//
//   - Plan is the per-package state: collected specs and active generators.
//   - Lower performs syntax-only lowering of GONE declarations.
//   - Generator is the interface implemented by packages under gen/.
//   - Oracle is a narrow view of types2 information. The implementation lives
//     in cmd/compile/internal/noder, so this package does not depend on
//     types2 and can be tested in isolation.
//
// Nothing in this package writes files. `-gone-dump-gen` and
// `-gone-write-gen` are debug/tooling features on top of it.
//
// See gone/doc/00.architecture.md and gone/doc/02.generator.md for the design.
package gone
