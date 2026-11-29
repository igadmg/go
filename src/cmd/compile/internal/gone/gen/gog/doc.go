// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gog generates constructors, Init/Prepare/Defer methods and input
// wiring for entities, components and systems.
//
// It is a port of pkg/gogen-gog from mengine. It is an annotation-mode
// generator: it does not introduce new syntax and runs on the AST the compiler
// has already parsed. See gone/doc/02.generator.md.
package gog
