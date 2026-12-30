// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gog is the runtime side of the gog generator.
//
// The generated code calls the methods of the entity and its components
// directly, found by name: Construct, Init, Prepare, OnDispose (Dispose of a
// component) and their
// persistent and transient parts, with the signatures of the protocol in
// gone/doc/14.external-generators.md §6. The package declares no interface
// for them: the parameters of Init are the type's own, so no Go interface
// could name them. Input schemes are generated as code too: the item types
// declare field templates in a gog:"input" tag, so the compiler checks the
// result (14.external-generators.md §6.5).
package gog
