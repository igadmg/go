// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gog is the runtime side of the gog generator.
//
// The generated code calls the methods of the entity and its components
// directly, so the runtime is deliberately tiny: it only names the lifecycle
// contract. A type may implement any subset of these interfaces; gog checks
// for the method before generating a call.
package gog

// Initializer is implemented by a component or entity that wants to take part
// in the Init pass.
type Initializer interface{ Init() }

// Preparer is implemented by a component or entity that wants to take part in
// the Prepare pass.
type Preparer interface{ Prepare() }

// Deferrer is implemented by a component or entity that wants to take part in
// the Defer pass.
type Deferrer interface{ Defer() }
