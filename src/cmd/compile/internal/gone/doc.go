// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gone implements the GONE front-end of the compiler.
//
// A .go file is plain Go: it compiles to the same code as with the upstream
// compiler. In a .gone file the front-end understands on top of that a small set
// of declaration forms (entity, query, world, bits), whose keywords cannot be
// names there (gone/doc/01.language.md §1), and runs code
// generators on the syntax tree that the compiler has already parsed.
//
// The package is deliberately split from the compiler plumbing:
//
//   - Plan is the per-package state: collected specs and active generators.
//   - Lower performs syntax-only lowering of GONE declarations.
//   - Generator is the interface implemented by packages under gen/.
//   - Imports describes imported packages; its implementation lives in
//     cmd/compile/internal/noder, so this package does not depend on types2
//     and can be tested in isolation.
//
// The package itself writes files only for the dump flags (-gone-dump-gen,
// -gone-dump-schema) and the materialized view (-gone-materialize). The ecs
// generator additionally keeps its version manifest and package metadata in the
// source directory.
//
// See gone/doc/00.architecture.md and gone/doc/02.generator.md for the design.
package gone
