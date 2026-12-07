// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gen implements the net generator.
//
// It scans entity methods named rpc_<Name> and generates a registration table
// plus a parameter struct per method. The entity is resolved by id through the
// generated <Entity>Ref, so net works with the same storage registry as the
// rest of GONE and needs no transport of its own.
package gen

import (
	"fmt"
	"go/format"
	"go/types"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gone.ext/sdk"
)

// Name is the generator name used by gone.ext.
const Name = "net"

type Generator struct{}

func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return Name }

func (g *Generator) Generate(ctx *sdk.Context) ([]sdk.File, error) {
	var files []sdk.File
	for _, pkg := range ctx.Packages {
		if pkg.Types == nil {
			return nil, fmt.Errorf("%s: no type information", pkg.PkgPath)
		}
		src, err := generatePackage(&packagesPackage{Name: pkg.Name, Types: pkg.Types})
		if err != nil {
			return nil, fmt.Errorf("%s: %v", pkg.PkgPath, err)
		}
		if src == "" {
			continue
		}
		files = append(files, sdk.File{
			Package: pkg.PkgPath,
			Name:    "0.gen_net.go",
			Content: src,
		})
	}
	return files, nil
}

type entity struct {
	name   string
	typ    *types.Named
	meth   []*types.Func
	remote []*types.Func
}

func generatePackage(pkg *packagesPackage) (string, error) {
	entities, err := rpcEntities(pkg.Types)
	if err != nil {
		return "", err
	}
	if len(entities) == 0 {
		return "", nil
	}
	for _, name := range []string{"Rpc_Register", "Rpc_TypeFuncsMap"} {
		if pkg.Types.Scope().Lookup(name) != nil {
			return "", fmt.Errorf("%s is already declared", name)
		}
	}
	for _, e := range entities {
		for _, fn := range e.meth {
			name := strings.TrimPrefix(fn.Name(), "rpc_")
			for _, decl := range []string{
				"rpc_" + e.name + "_" + name + "_params",
				"Rpc_id_" + e.name + "_" + name,
			} {
				if pkg.Types.Scope().Lookup(decl) != nil {
					return "", fmt.Errorf("%s is already declared", decl)
				}
			}
		}
		for _, fn := range e.remote {
			name := strings.TrimPrefix(fn.Name(), "rpc_remote_")
			for _, decl := range []string{
				"rpc_" + e.name + "_remote_" + name + "_params",
				"Rpc_id_" + e.name + "_remote_" + name,
				"Remote_" + e.name,
			} {
				if pkg.Types.Scope().Lookup(decl) != nil {
					return "", fmt.Errorf("%s is already declared", decl)
				}
			}
		}
	}

	p := newPrinter(pkg.Types)
	var body strings.Builder
	for _, e := range entities {
		if err := generateEntity(p, &body, e); err != nil {
			return "", err
		}
		if err := generateRemote(p, &body, e); err != nil {
			return "", err
		}
	}
	// The runtime import is added by generateEntity through the printer; the
	// table variable needs it even before the first map entry.
	p.qualify(types.NewPackage("gone.ext/net", "gonenet"))
	for _, e := range entities {
		if len(e.meth) > 0 {
			p.qualify(types.NewPackage("ecs", "ecs"))
			break
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name)
	p.writeImports(&b)
	fmt.Fprintf(&b, "var Rpc_TypeFuncsMap gonenet.RpcTypeFuncsMap\n\n")
	fmt.Fprintf(&b, "func Rpc_Register(codec *gonenet.Codec) gonenet.RpcTypeFuncsMap {\n")
	fmt.Fprintf(&b, "\tRpc_TypeFuncsMap = gonenet.RpcTypeFuncsMap{\n")
	for _, e := range entities {
		generateEntityEntry(p, &b, e)
	}
	fmt.Fprintf(&b, "\t}\n\treturn Rpc_TypeFuncsMap\n}\n")
	b.WriteString(body.String())

	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated code: %v\n%s", err, b.String())
	}
	return string(src), nil
}

// packagesPackage is the subset of the loaded package used here.
type packagesPackage struct {
	Name  string
	Types *types.Package
}

func rpcEntities(pkg *types.Package) ([]*entity, error) {
	var out []*entity
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok || !isEntity(st) || storageType(pkg, name) == nil {
			continue // abstract entities cannot be resolved by id
		}
		var methods, remote []*types.Func
		for i := 0; i < named.NumMethods(); i++ {
			fn := named.Method(i)
			switch {
			case strings.HasPrefix(fn.Name(), "rpc_remote_"):
				remote = append(remote, fn)
			case strings.HasPrefix(fn.Name(), "rpc_"):
				sig := fn.Type().(*types.Signature)
				if sig.Results().Len() > 1 {
					return nil, fmt.Errorf("%s.%s: rpc methods must return at most one value", name, fn.Name())
				}
				methods = append(methods, fn)
			}
		}
		if len(methods) == 0 && len(remote) == 0 {
			continue
		}
		sort.Slice(methods, func(i, j int) bool { return methods[i].Name() < methods[j].Name() })
		sort.Slice(remote, func(i, j int) bool { return remote[i].Name() < remote[j].Name() })
		out = append(out, &entity{name: name, typ: named, meth: methods, remote: remote})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// storageType returns the <Name>Storage of a concrete entity, or nil for an
// abstract one, which has no storage and cannot be resolved by id.
func storageType(pkg *types.Package, name string) *types.Named {
	tn, ok := pkg.Scope().Lookup(name + "Storage").(*types.TypeName)
	if !ok || tn.IsAlias() {
		return nil
	}
	named, _ := tn.Type().(*types.Named)
	return named
}

// isEntity reports an entity: its struct, or the struct of an embedded base,
// has the MetaTag marker tagged ecs:"archetype" that GONE lowering keeps.
func isEntity(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		named, ok := f.Type().(*types.Named)
		if !ok {
			continue
		}
		if named.Obj().Name() == "MetaTag" {
			if tag := reflect.StructTag(st.Tag(i)).Get("ecs"); tag == "archetype" || strings.HasPrefix(tag, "archetype,") {
				return true
			}
			continue
		}
		if bst, ok := named.Underlying().(*types.Struct); ok && isEntity(bst) {
			return true
		}
	}
	return false
}

func generateEntityEntry(p *printer, b *strings.Builder, e *entity) {
	fmt.Fprintf(b, "\t\t_%sType.Id: gonenet.RpcFuncsMap{\n", e.name)
	for _, fn := range e.meth {
		name := strings.TrimPrefix(fn.Name(), "rpc_")
		fmt.Fprintf(b, "\t\t\tRpc_id_%s_%s: func(id ecs.Id, data any) (any, bool) {\n", e.name, name)
		fmt.Fprintf(b, "\t\t\t\te, ok := ecs.MakeRef[%s](id).Load()\n", e.name)
		fmt.Fprintf(b, "\t\t\t\tif !ok {\n\t\t\t\t\treturn nil, false\n\t\t\t\t}\n")
		sig := fn.Type().(*types.Signature)
		if sig.Params().Len() > 0 {
			fmt.Fprintf(b, "\t\t\t\tparams, ok := data.(rpc_%s_%s_params)\n", e.name, name)
			fmt.Fprintf(b, "\t\t\t\tif !ok {\n\t\t\t\t\treturn nil, false\n\t\t\t\t}\n")
		} else {
			fmt.Fprintf(b, "\t\t\t\tif data != nil {\n\t\t\t\t\treturn nil, false\n\t\t\t\t}\n")
		}
		var args []string
		seen := map[string]bool{}
		for i := 0; i < sig.Params().Len(); i++ {
			v := sig.Params().At(i)
			field := exportName(v.Name())
			if v.Name() == "" || v.Name() == "_" || seen[field] {
				field = fmt.Sprintf("Arg%d", i)
			}
			seen[field] = true
			arg := "params." + field
			if sig.Variadic() && i == sig.Params().Len()-1 {
				arg += "..."
			}
			args = append(args, arg)
		}
		call := fmt.Sprintf("e.%s(%s)", fn.Name(), strings.Join(args, ", "))
		switch sig.Results().Len() {
		case 0:
			fmt.Fprintf(b, "\t\t\t\t%s\n\t\t\t\treturn nil, true\n", call)
		case 1:
			fmt.Fprintf(b, "\t\t\t\treturn %s, true\n", call)
		default:
			// The protocol returns one any; a multi-result method needs a
			// result struct, which is a separate feature.
			fmt.Fprintf(b, "\t\t\t\treturn nil, false\n")
		}
		fmt.Fprintf(b, "\t\t\t},\n")
	}
	fmt.Fprintf(b, "\t\t},\n")
}

func generateEntity(p *printer, b *strings.Builder, e *entity) error {
	if len(e.meth) == 0 {
		return nil
	}
	for _, fn := range e.meth {
		name := strings.TrimPrefix(fn.Name(), "rpc_")
		sig := fn.Type().(*types.Signature)
		if sig.Params().Len() > 0 {
			fmt.Fprintf(b, "\ntype rpc_%s_%s_params struct {\n", e.name, name)
			seen := map[string]bool{}
			for i := 0; i < sig.Params().Len(); i++ {
				v := sig.Params().At(i)
				field := exportName(v.Name())
				if v.Name() == "" || v.Name() == "_" || seen[field] {
					field = fmt.Sprintf("Arg%d", i)
				}
				seen[field] = true
				fmt.Fprintf(b, "\t%s %s\n", field, p.typeString(v.Type()))
			}
			b.WriteString("}\n")
		}
	}
	fmt.Fprintf(b, "\nconst (\n")
	for i, fn := range e.meth {
		name := strings.TrimPrefix(fn.Name(), "rpc_")
		if i == 0 {
			fmt.Fprintf(b, "\tRpc_id_%s_%s = iota + 1\n", e.name, name)
		} else {
			fmt.Fprintf(b, "\tRpc_id_%s_%s\n", e.name, name)
		}
	}
	fmt.Fprintf(b, "\tRpc_id_%s_last = Rpc_id_%s_%s\n)\n", e.name, e.name, strings.TrimPrefix(e.meth[len(e.meth)-1].Name(), "rpc_"))
	return nil
}

func generateRemote(p *printer, b *strings.Builder, e *entity) error {
	if len(e.meth) == 0 && len(e.remote) == 0 {
		return nil
	}
	alias := p.qualify(types.NewPackage("gone.ext/net", "gonenet"))
	fmt.Fprintf(b, "\n// Remote_%s is the client proxy for %s rpc methods.\n", e.name, e.name)
	fmt.Fprintf(b, "type Remote_%s struct { %s.Remote }\n", e.name, alias)
	seen := map[string]bool{}
	gen := func(fn *types.Func, remote bool) {
		name := strings.TrimPrefix(fn.Name(), "rpc_")
		prefix := "rpc_" + e.name + "_"
		id := "Rpc_id_" + e.name + "_"
		if remote {
			name = strings.TrimPrefix(fn.Name(), "rpc_remote_")
			prefix = "rpc_" + e.name + "_remote_"
			id = "Rpc_id_" + e.name + "_remote_"
		}
		if seen[name] {
			return
		}
		seen[name] = true
		sig := fn.Type().(*types.Signature)
		if remote && sig.Params().Len() > 0 {
			fmt.Fprintf(b, "\ntype %s%s_params struct {\n", prefix, name)
			fields := map[string]bool{}
			for i := 0; i < sig.Params().Len(); i++ {
				v := sig.Params().At(i)
				field := exportName(v.Name())
				if v.Name() == "" || v.Name() == "_" || fields[field] {
					field = fmt.Sprintf("Arg%d", i)
				}
				fields[field] = true
				fmt.Fprintf(b, "\t%s %s\n", field, p.typeString(v.Type()))
			}
			b.WriteString("}\n")
		}
		// Method arguments.
		var params []string
		var fields []string
		fnames := map[string]bool{}
		for i := 0; i < sig.Params().Len(); i++ {
			v := sig.Params().At(i)
			field := exportName(v.Name())
			if v.Name() == "" || v.Name() == "_" || fnames[field] {
				field = fmt.Sprintf("Arg%d", i)
			}
			fnames[field] = true
			arg := strings.ToLower(field[:1]) + field[1:]
			params = append(params, arg+" "+p.typeString(v.Type()))
			fields = append(fields, field+": "+arg)
		}
		var body string
		if len(fields) == 0 {
			body = fmt.Sprintf("return r.Remote.Call(%s%s, nil)", id, name)
		} else {
			body = fmt.Sprintf("return r.Remote.Call(%s%s, %s{%s})", id, name, prefix+name+"_params", strings.Join(fields, ", "))
		}
		fmt.Fprintf(b, "\nfunc (r Remote_%s) %s(%s) (any, error) {\n\t%s\n}\n", e.name, name, strings.Join(params, ", "), body)
	}
	for _, fn := range e.meth {
		gen(fn, false)
	}
	for _, fn := range e.remote {
		gen(fn, true)
	}
	if len(e.remote) > 0 {
		fmt.Fprintf(b, "\nconst (\n")
		for i, fn := range e.remote {
			name := strings.TrimPrefix(fn.Name(), "rpc_remote_")
			if i == 0 {
				fmt.Fprintf(b, "\tRpc_id_%s_remote_%s = iota + 1\n", e.name, name)
			} else {
				fmt.Fprintf(b, "\tRpc_id_%s_remote_%s\n", e.name, name)
			}
		}
		fmt.Fprintf(b, "\tRpc_id_%s_remote_last = Rpc_id_%s_remote_%s\n)\n", e.name, e.name, strings.TrimPrefix(e.remote[len(e.remote)-1].Name(), "rpc_remote_"))
	}
	return nil
}

func exportName(s string) string {
	if s == "" || s == "_" {
		return "Arg"
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// printer is shared with gog in spirit but kept local: the two generators are
// independent modules.
type printer struct {
	pkg     *types.Package
	imports map[string]string
	aliases map[string]bool
}

func newPrinter(pkg *types.Package) *printer {
	return &printer{pkg: pkg, imports: map[string]string{}, aliases: map[string]bool{}}
}

func (p *printer) qualify(q *types.Package) string {
	if q == nil || q == p.pkg {
		return ""
	}
	if alias, ok := p.imports[q.Path()]; ok {
		return alias
	}
	alias := q.Name()
	for p.aliases[alias] {
		alias += "x"
	}
	p.aliases[alias] = true
	p.imports[q.Path()] = alias
	return alias
}

func (p *printer) typeString(t types.Type) string {
	return types.TypeString(t, p.qualify)
}

func (p *printer) writeImports(b *strings.Builder) {
	if len(p.imports) == 0 {
		return
	}
	var paths []string
	for path := range p.imports {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	b.WriteString("import (\n")
	for _, path := range paths {
		fmt.Fprintf(b, "\t%s %q\n", p.imports[path], path)
	}
	b.WriteString(")\n\n")
}
