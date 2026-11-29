// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ecs implements the entity-component-system runtime used by GONE.
//
// It started as the external module github.com/Mishka-Squat/goecs and was
// moved into GOROOT so that GONE code can import it as "ecs" without a module
// dependency. Its supporting packages are also part of this standard library
// fork: goex/..., gamemath/vector2 and xiter.
//
// The package provides entity ids, typed storages, archetype blocks, queries,
// references, events, systems, tasks and a world. See gone/doc/09.id-layout.md
// for the 64-bit Id layout.
package ecs
