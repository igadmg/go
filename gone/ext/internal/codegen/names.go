// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import (
	"fmt"
	"go/types"
)

// Names is the registry of the names of one scope: a package with the imports
// of its generated file, the members of a type, or the locals of a function.
// A generator takes every name it writes into a scope from its registry, so
// that no two declarations meet.
type Names struct {
	scope *types.Scope      // the declarations of the package, or nil
	by    map[string]string // name -> what has it
}

// PackageNames returns the names of package pkg: its declarations and the
// predeclared names, which generated code uses.
func PackageNames(pkg *types.Package) *Names {
	n := LocalNames()
	if pkg != nil {
		n.scope = pkg.Scope()
	}
	for _, name := range types.Universe.Names() {
		n.by[name] = "a predeclared name"
	}
	return n
}

// MemberNames returns the names of the fields of struct type t. The methods
// are left out: one that the user declared is not generated.
func MemberNames(t types.Type) *Names {
	n := LocalNames()
	if st, ok := t.Underlying().(*types.Struct); ok {
		for i := 0; i < st.NumFields(); i++ {
			n.by[st.Field(i).Name()] = "a field"
		}
	}
	return n
}

// LocalNames returns the registry of a function, or of any other scope, with
// the names that are taken from the start.
func LocalNames(taken ...string) *Names {
	n := &Names{by: map[string]string{}}
	for _, name := range taken {
		n.by[name] = "a reserved name"
	}
	return n
}

// Owner returns what has name, or "" if it is free.
func (n *Names) Owner(name string) string {
	if n.scope != nil && n.scope.Lookup(name) != nil {
		return "a declaration of the package"
	}
	return n.by[name]
}

// Take takes name for owner if it is free, and reports whether it was.
func (n *Names) Take(name, owner string) bool {
	if n.Owner(name) != "" {
		return false
	}
	n.by[name] = "the name generated for " + owner
	return true
}

// Declare takes for owner a name that cannot be another one.
func (n *Names) Declare(name, owner string) error {
	if has := n.Owner(name); has != "" {
		return fmt.Errorf("%s: generated name %s clashes with %s", owner, name, has)
	}
	n.Take(name, owner)
	return nil
}

// Fresh takes the first free one of name, prefix+name+suffix and so on.
func (n *Names) Fresh(prefix, name, suffix string) string {
	for !n.Take(name, name) {
		name = prefix + name + suffix
	}
	return name
}
