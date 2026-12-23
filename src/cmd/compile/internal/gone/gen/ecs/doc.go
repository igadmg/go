// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ecs generates world storage and queries for GONE entity, query and
// world declarations. Components are ordinary Go structs.
//
// It is a port of pkg/gogen-ecs from mengine, adapted to run inside the
// compiler on the already parsed syntax tree.
//
// The generator reads the Specs that the front-end collected from
// `type X entity|query|world { ... }`. A package without them is generated
// for only if it declares events or components with a DTO (Applicable). A
// plain struct with an `ecs:"archetype"` tag is not an entity.
//
// Besides Go code it reads and writes two files in the package source
// directory: the version manifest 0.gone_schema.json and the package metadata
// 0.gone_meta.json used by the global query phase (gone/doc/04.decisions.md,
// D28). See gone/doc/01.language.md §4 for what is generated.
package ecs
