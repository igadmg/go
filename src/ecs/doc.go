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
// The package provides entity ids (Id), typed storages (BaseStorage,
// ComponentStorage), blocks of entities, references (Ref), event queues
// (Events), systems and tasks. The entities, components, queries and worlds
// of a program are declared in GONE, and the compiler generates their code
// over this package. A declared world only holds storages; the type World of
// this package is a scheduler of systems, which generated code does not use.
//
// Save and Load write and read whole worlds. Every saved type has a version
// and a hash of its structure (Schema); a component that changed since the
// save needs a function given to RegisterMigration. Save, Load and PackWorlds
// renumber entities and run only between frames (BetweenFrames).
//
// See gone/doc/09.id-layout.md for the 64-bit Id layout, 12.defects.md there
// for what the runtime does not check and 13.save-format.md for the saves.
package ecs
