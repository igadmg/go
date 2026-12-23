// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
)

// emitRegisterWorld emits RegisterWorld. It is false when the package
// cannot name the runtime: then nothing more is generated.
func (p *pkgState) emitRegisterWorld() (bool, error) {
	sink := p.sink
	entities, firstSpec, worldSpecs := p.entities, p.firstSpec, p.worldSpecs
	// RegisterWorld registers the package's types and assigns the ids of its
	// worlds. A package whose worlds hold only imported entities has no types
	// of its own but still needs the world ids.
	var regSpec *gone.Spec
	if len(entities) > 0 {
		regSpec = entities[0].spec
	} else if len(p.componentTypeVars) > 0 {
		regSpec = firstSpec
	} else {
		for _, ws := range worldSpecs {
			if ws.File != nil {
				regSpec = ws
				break
			}
		}
	}
	if regSpec != nil {
		alias, ok := gone.CodeAlias(regSpec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(regSpec.Pos(), "ecs: %s: add import %q", regSpec.Name(), runtimePath)
			return false, nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "package %s\n\n", packageName(regSpec))
		gone.Line(&b, regSpec.Pos())
		fmt.Fprintf(&b, "var EcsPackage *%s.Package\n\n", alias)
		b.WriteString("func RegisterWorld() {\n")
		fmt.Fprintf(&b, "\tEcsPackage = %s.RegisterPackage(%q, []*%s.TypeId{\n", alias, p.pkg, alias)
		for _, em := range entities {
			if !em.abstract {
				fmt.Fprintf(&b, "\t\t&_%sType,\n", em.name)
			}
		}
		fmt.Fprintf(&b, "\t}, []*%s.TypeDesc{\n", alias)
		for _, d := range p.descVars {
			fmt.Fprintf(&b, "\t\t%s,\n", d)
		}
		b.WriteString("\t})\n")
		if len(p.componentTypeVars) > 0 {
			fmt.Fprintf(&b, "\t%s.RegisterComponents(EcsPackage, []*%s.TypeId{\n", alias, alias)
			for _, v := range p.componentTypeVars {
				fmt.Fprintf(&b, "\t\t%s,\n", v)
			}
			b.WriteString("\t})\n")
		}
		for _, ws := range worldSpecs {
			if ws.File == nil {
				continue
			}
			if _, ok := gone.CodeAlias(ws.File, runtimePath, runtimeName); !ok {
				// The code of a world goes to its own file (emitWorldSaves).
				sink.Errorf(ws.Pos(), "ecs: world %s: add import %q", ws.Name(), runtimePath)
				continue
			}
			fmt.Fprintf(&b, "\t_%sId = %s.RegisterWorld(%q)\n", ws.Name(), alias, p.pkg+"."+ws.Name())
		}
		b.WriteString("}\n\n")
		b.WriteString("func init() { RegisterWorld() }\n")
		decls, err := gone.ParseGenerated(b.String())
		if err != nil {
			return false, fmt.Errorf("ecs: generated RegisterWorld: %w", err)
		}
		p.outputs = append(p.outputs, gone.Output{File: regSpec.File, Decls: decls})
	}

	return true, nil
}
