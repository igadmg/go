// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command toy-gen is a smoke-test external generator. It proves the driver
// protocol without depending on gog or net.
package main

import (
	"fmt"
	"go/types"

	"gone.ext/sdk"
)

type generator struct{}

func (generator) Name() string { return "toy" }

func (generator) Generate(ctx *sdk.Context) ([]sdk.File, error) {
	var files []sdk.File
	for _, pkg := range ctx.Packages {
		obj := pkg.Types.Scope().Lookup("Toy")
		if obj == nil {
			continue
		}
		st, ok := obj.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		fields := ""
		for i := 0; i < st.NumFields(); i++ {
			fields += fmt.Sprintf("\t// %s %s\n", st.Field(i).Name(), st.Field(i).Type())
		}
		files = append(files, sdk.File{
			Package: pkg.PkgPath,
			Name:    "0.gen_toy.go",
			Content: fmt.Sprintf("package %s\n\nfunc ToyGenerated() int { return %d }\n\n%s", pkg.Name, st.NumFields(), fields),
		})
	}
	return files, nil
}

func main() { sdk.Main(generator{}) }
