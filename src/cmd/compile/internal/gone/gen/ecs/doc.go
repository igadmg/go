// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ecs generates world storage and queries for GONE entity, query and
// world declarations. Components are ordinary Go structs.
//
// It is a port of pkg/gogen-ecs from mengine, adapted to run inside the
// compiler on the already parsed syntax tree.
//
// Modes:
//   - ModeSyntax: `type X entity { ... }` declarations are lowered into
//     Specs by the front-end.
//   - ModeAnnotation: legacy `struct` declarations with `ecs:"..."` tags are
//     accepted during migration. Both forms must produce the same specs.
//
// Nothing is implemented yet; see gone/doc/02.generator.md for the porting
// plan and the golden-test strategy.
package ecs
