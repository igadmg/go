// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"path/filepath"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// renamedMethods are the names of methods that ecs and gog called before D139.
// They look for a method when the program or the generator runs, so one left
// under its old name would never be called, without a word, and what it
// releases would stay.
var renamedMethods = map[string]bool{
	"Defer":           true,
	"DeferTransient":  true,
	"DeferPersistent": true,
	"BeforeDefer":     true,
	"AfterDefer":      true,
}

// checkRenamedMethods reports the methods of the entities and the components
// names, and of the components embedded in them, that have such a name. A
// method with parameters was never one of them; gog calls one with results. gog has the same
// check for the components of packages without entities.
//
// The output of a generator (0.gen_*.go) is left out: one of before D139 has
// the old names, and an error would stop the build that gone reads to write it
// anew.
func (c *components) checkRenamedMethods(files []*syntax.File, entities []*entityMeta, names map[string]bool, sink gone.Sink) {
	kind := make(map[string]string)
	var add func(key string)
	add = func(key string) {
		if kind[key] != "" || c.decl[key] == nil {
			return
		}
		kind[key] = "component"
		for _, e := range c.embedded(key) {
			add(e.key)
		}
	}
	for name := range names {
		add(name)
	}
	for _, em := range entities {
		kind[em.name] = "entity"
	}
	for _, f := range files {
		if f == nil || strings.HasPrefix(filepath.Base(f.Pos().RelFilename()), "0.gen_") {
			continue
		}
		for _, d := range f.DeclList {
			fn, ok := d.(*syntax.FuncDecl)
			if !ok || fn.Recv == nil || !renamedMethods[fn.Name.Value] || len(fn.Type.ParamList) != 0 {
				continue
			}
			if typ, _ := receiver(fn); kind[typ] != "" {
				old := fn.Name.Value
				sink.Errorf(fn.Name.Pos(), "ecs: method %s of the %s %s is called %s now, and nothing calls %s: rename it (D139)", old, kind[typ], typ, strings.Replace(old, "Defer", "Dispose", 1), old)
			}
		}
	}
}
