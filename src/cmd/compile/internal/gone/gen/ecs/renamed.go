// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"path/filepath"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// renamedMethods are the names of methods that ecs and gog called before D139.
// They look for a method when the program or the generator runs, so one left
// under its old name would never be called, without a word, and what it
// releases would stay.
var renamedMethods = map[string]string{
	"Defer":           "Dispose",
	"DeferTransient":  "DisposeTransient",
	"DeferPersistent": "DisposePersistent",
	"BeforeDefer":     "BeforeDispose",
	"AfterDefer":      "AfterDispose",
}

// entityHooks are the names that a method of an entity had before D152, and the
// hook it is now. Dispose, Store and Restore of a ref do the whole thing and call
// the hook.
var entityHooks = map[string]string{
	"Defer":   "OnDispose",
	"Dispose": "OnDispose",
	"Store":   "OnStore",
	"Restore": "OnRestore",
}

// refHooks are the methods of an entity that a ref to it calls, and the number
// of their parameters.
var refHooks = map[string]int{
	"OnDispose":          0,
	"OnStore":            0,
	"OnRestore":          0,
	"DisposeTransient":   0,
	"DisposePersistent":  0,
	"ConstructTransient": 1,
	"InitTransient":      1,
}

// checkMethodName returns what is wrong with the method fn of the entity or
// component typ, or "".
func checkMethodName(kind, typ string, fn *syntax.FuncDecl) string {
	name := fn.Name.Value
	noParams := len(fn.Type.ParamList) == 0
	bare := noParams && len(fn.Type.ResultList) == 0
	if kind == "entity" {
		switch hook := entityHooks[name]; {
		case name == "Dispose":
			// The compiler generates it: with parameters it would hide that.
			return fmt.Sprintf("ecs: Dispose of the entity %s is generated and frees it: name what it does then OnDispose (D152)", typ)
		case hook != "" && (bare || name == "Defer" && noParams):
			return fmt.Sprintf("ecs: method %s of the entity %s is the hook %s now, and nothing calls %s: rename it (D152)", name, typ, hook, name)
		case (name == "OnDispose" || name == "OnStore" || name == "OnRestore") && !bare:
			return fmt.Sprintf("ecs: %s of the entity %s has parameters or results, so nothing calls it: the hook is func (e %s) %s() (D152)", name, typ, typ, name)
		}
		// A ref looks for its hooks in the value of the entity, which has no
		// methods with a pointer receiver.
		params, isHook := refHooks[name]
		if _, pointer := receiver(fn); pointer && isHook && params == len(fn.Type.ParamList) && len(fn.Type.ResultList) == 0 {
			return fmt.Sprintf("ecs: %s of the entity %s has a pointer receiver, so a ref to the entity does not call it: declare it on %s (D152)", name, typ, typ)
		}
	} else if name == "OnDispose" && noParams {
		return fmt.Sprintf("ecs: OnDispose is a hook of entities, and nothing calls that of the component %s: name it Dispose (D152)", typ)
	}
	if now := renamedMethods[name]; now != "" && noParams {
		return fmt.Sprintf("ecs: method %s of the %s %s is called %s now, and nothing calls %s: rename it (D139)", name, kind, typ, now, name)
	}
	return ""
}

// checkRenamedMethods reports the methods of the entities and the components
// names, and of the components embedded in them, that nothing would call
// (checkMethodName). gog has the same check for the components of packages
// without entities.
//
// The output of a generator (0.gen_*.go) is left out: an old one has the old
// names, and an error would stop the build that gone reads to write it anew.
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
			if !ok || fn.Recv == nil {
				continue
			}
			if typ, _ := receiver(fn); kind[typ] != "" {
				if msg := checkMethodName(kind[typ], typ, fn); msg != "" {
					sink.Errorf(fn.Name.Pos(), "%s", msg)
				}
			}
		}
	}
}
