// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gen implements the net generator.
//
// It scans entity methods named rpc_<Name> (server methods) and
// rpc_remote_<Name> (methods of the other peer) and generates a registration
// table, a parameter struct per method, a Remote_<Entity> client proxy and
// the wire ids. The entity is resolved by id through the generated
// <Entity>Ref, so net works with the same storage registry as the rest of
// GONE and needs no transport of its own.
//
// # Ids
//
// The ids of an entity's own rpc methods are numbered by method name:
//
//	Rpc_id_<E>_<m> = iota + 1 [+ Rpc_id_<Base>_last]
//	Rpc_id_<E>_last = the last of them (or Rpc_id_<Base>_last without own methods)
//
// An entity with a base entity (it embeds the base's struct; the base may be
// abstract and in another package) continues the numbering of its base, so
// the ids of a chain never overlap, and the dispatch table of a concrete
// entity contains the methods of its whole chain under their declaring
// entity's ids: a call by a base id works on a derived entity.
// Rpc_id_<E>_last exists for every entity whose chain has rpc methods; a base
// chain without rpc methods is offset 0.
//
// The remote ids follow the same scheme below zero:
//
//	Rpc_id_<E>_remote_<m> = -(iota + 1) [+ Rpc_id_<Base>_remote_last]
//
// so server and remote ids never overlap, whatever the chains are, and one
// table dispatches both (D90). A peer is built from the same code as the
// other one: the rpc_remote_ method another peer calls through its
// Remote_<E> proxy runs here.
//
// Ids shift when a method is added, removed or renamed anywhere in a chain:
// peers must be built from the same rpc schema. Rpc_SchemaHash, a FNV-64a
// hash of the package's rpc schema (entities, methods, ids, parameter and
// result types), is recorded in the Codec by Rpc_Register; a transport sends
// Codec.SchemaHash in its handshake and checks the peer's with
// Codec.CheckSchema.
//
// # Names
//
// Generated names join their parts with '_'. Every generated top-level name
// is checked against the package scope and against the other generated
// names; a clash is an error, never a silent rename.
package gen

import (
	"fmt"
	"go/format"
	"go/types"
	"hash/fnv"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gone.ext/sdk"
)

// Name is the generator name used by gone.ext.
const Name = "net"

// netPath and ecsPath are the runtime packages of generated code.
const (
	netPath = "gone.ext/net"
	ecsPath = "ecs"
)

type Generator struct{}

func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return Name }

func (g *Generator) Generate(ctx *sdk.Context) ([]sdk.File, error) {
	var files []sdk.File
	generating := make(map[string]bool, len(ctx.Packages))
	for _, pkg := range ctx.Packages {
		generating[pkg.PkgPath] = true
	}
	for _, pkg := range ctx.Packages {
		if pkg.Types == nil {
			return nil, fmt.Errorf("%s: no type information", pkg.PkgPath)
		}
		src, err := generatePackage(&packagesPackage{Name: pkg.Name, Types: pkg.Types, Generating: generating})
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

// packagesPackage is the subset of the loaded package used here.
type packagesPackage struct {
	Name  string
	Types *types.Package
	// Generating are the paths of the packages this run generates: a base
	// of one of them gets its net code in the same run.
	Generating map[string]bool
}

// entity is an entity type of the generated package or of a package it
// imports (a base), with its rpc schema.
type entity struct {
	name     string
	typ      *types.Named
	local    bool // declared in the generated package
	concrete bool // has a <Name>Storage: resolvable by id

	bases    []*types.Named // embedded base entities
	base     *entity        // the base entity, or nil
	baseVar  *types.Var     // the embedded field of the base
	meth     []*types.Func  // own rpc_ methods, by name
	remote   []*types.Func  // own rpc_remote_ methods, by name
	hasRPC   bool           // the chain has server methods
	hasRem   bool           // the chain has remote methods
	srvFirst int            // the base's last server id
	remFirst int            // the base's last remote id
}

// listed reports an entity that gets generated declarations.
func (e *entity) listed() bool { return e.hasRPC || e.hasRem }

// chain returns the entities from the root base to e.
func (e *entity) chain() []*entity {
	var out []*entity
	for x := e; x != nil; x = x.base {
		out = append(out, x)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

type loader struct {
	local *types.Package
	seen  map[*types.TypeName]*entity
}

// load returns the entity of named, or nil when it is not an entity.
func (l *loader) load(named *types.Named) (*entity, error) {
	if e, ok := l.seen[named.Obj()]; ok {
		if e == nil {
			return nil, fmt.Errorf("%s: cyclic entity inheritance", named.Obj().Name())
		}
		return e, nil
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok || !isEntity(st) {
		return nil, nil
	}
	l.seen[named.Obj()] = nil // in progress
	pkg := named.Obj().Pkg()
	e := &entity{
		name:     named.Obj().Name(),
		typ:      named,
		local:    pkg == l.local,
		concrete: storageType(pkg, named.Obj().Name()) != nil,
	}
	for i := 0; i < named.NumMethods(); i++ {
		fn := named.Method(i)
		if !strings.HasPrefix(fn.Name(), "rpc_") {
			continue
		}
		// Both kinds are dispatched (D90): one result at most.
		if fn.Type().(*types.Signature).Results().Len() > 1 {
			return nil, fmt.Errorf("%s.%s: rpc methods must return at most one value", e.name, fn.Name())
		}
		if strings.HasPrefix(fn.Name(), "rpc_remote_") {
			e.remote = append(e.remote, fn)
		} else {
			e.meth = append(e.meth, fn)
		}
	}
	sort.Slice(e.meth, func(i, j int) bool { return e.meth[i].Name() < e.meth[j].Name() })
	sort.Slice(e.remote, func(i, j int) bool { return e.remote[i].Name() < e.remote[j].Name() })
	e.hasRPC = len(e.meth) > 0
	e.hasRem = len(e.remote) > 0
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		bn, ok := f.Type().(*types.Named)
		if !ok {
			continue
		}
		b, err := l.load(bn)
		if err != nil {
			return nil, err
		}
		if b == nil {
			continue
		}
		e.bases = append(e.bases, bn)
		e.hasRPC = e.hasRPC || b.hasRPC
		e.hasRem = e.hasRem || b.hasRem
		if e.base == nil {
			e.base, e.baseVar = b, f
		}
	}
	if b := e.base; b != nil {
		e.srvFirst = b.srvFirst + len(b.meth)
		e.remFirst = b.remFirst + len(b.remote)
	}
	l.seen[named.Obj()] = e
	return e, nil
}

// rpcEntities returns the entities of pkg whose chain has rpc methods, by
// name. Abstract entities are included: they get ids (so derived entities
// continue their numbering), parameter structs and a proxy, but no dispatch
// entry.
func rpcEntities(pkg *types.Package) ([]*entity, error) {
	l := &loader{local: pkg, seen: map[*types.TypeName]*entity{}}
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
		e, err := l.load(named)
		if err != nil {
			return nil, err
		}
		if e == nil || !e.listed() {
			continue
		}
		if len(e.bases) > 1 {
			var names []string
			for _, b := range e.bases {
				names = append(names, b.Obj().Name())
			}
			return nil, fmt.Errorf("%s: rpc inheritance needs at most one base entity, have %s", name, strings.Join(names, ", "))
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// storageType returns the <Name>Storage of a concrete entity, or nil for an
// abstract one, which has no storage and cannot be resolved by id.
func storageType(pkg *types.Package, name string) *types.Named {
	if pkg == nil {
		return nil
	}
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

func srvName(fn *types.Func) string { return strings.TrimPrefix(fn.Name(), "rpc_") }
func remName(fn *types.Func) string { return strings.TrimPrefix(fn.Name(), "rpc_remote_") }

// dispatchHelper reports whether e gets Rpc_Dispatch_<E>, through which
// derived entities of other packages call the methods they inherit from e
// (an rpc method is unexported, so it cannot be called from there).
func dispatchHelper(e *entity) bool {
	return (len(e.meth) > 0 || len(e.remote) > 0) && e.typ.Obj().Exported()
}

// names records the generated top-level names of a package.
type names struct {
	scope *types.Scope
	by    map[string]string // name -> who generated it
}

func (n *names) declare(name, owner string) error {
	if n.scope.Lookup(name) != nil {
		return fmt.Errorf("%s: generated name %s clashes with a declaration of the package", owner, name)
	}
	if prev, ok := n.by[name]; ok {
		return fmt.Errorf("%s: generated name %s clashes with the name generated for %s", owner, name, prev)
	}
	n.by[name] = owner
	return nil
}

// checkForeignBases reports a base entity of another package with rpc
// methods whose package has no net code and is not generated in this run:
// the derived code would name its ids and proxy, undefined when compiled
// (R37).
func checkForeignBases(entities []*entity, generating map[string]bool) error {
	for _, e := range entities {
		for a := e.base; a != nil; a = a.base {
			if a.local || !a.listed() {
				continue
			}
			p := a.typ.Obj().Pkg()
			if generating[p.Path()] || p.Scope().Lookup("Rpc_SchemaHash") != nil {
				continue
			}
			return fmt.Errorf("%s: the base %s.%s has rpc methods, but %s has no code of gone.ext/net: add net to its gone.ext and generate it first", e.name, p.Name(), a.name, p.Path())
		}
	}
	return nil
}

// proxyReserved are the fields and methods of net.Remote that a proxy
// method must not shadow.
var proxyReserved = []string{"Remote", "Id", "Epoch", "Caller", "Call", "EcsRemapIds", "EcsCloneIds"}

// declareNames checks every name generated for pkg.
func declareNames(pkg *types.Package, entities []*entity) error {
	n := &names{scope: pkg.Scope(), by: map[string]string{}}
	for _, name := range []string{"Rpc_Register", "Rpc_TypeFuncsMap", "Rpc_SchemaHash"} {
		if err := n.declare(name, "package "+pkg.Name()); err != nil {
			return err
		}
	}
	for _, e := range entities {
		decls := []string{"Remote_" + e.name}
		if e.hasRPC {
			decls = append(decls, "Rpc_id_"+e.name+"_last")
		}
		if e.hasRem {
			decls = append(decls, "Rpc_id_"+e.name+"_remote_last")
		}
		if dispatchHelper(e) {
			decls = append(decls, "Rpc_Dispatch_"+e.name)
		}
		for _, d := range decls {
			if err := n.declare(d, e.name); err != nil {
				return err
			}
		}
		for _, fn := range e.meth {
			owner := e.name + "." + fn.Name()
			decls := []string{"Rpc_id_" + e.name + "_" + srvName(fn)}
			if fn.Type().(*types.Signature).Params().Len() > 0 {
				decls = append(decls, "rpc_"+e.name+"_"+srvName(fn)+"_params")
			}
			for _, d := range decls {
				if err := n.declare(d, owner); err != nil {
					return err
				}
			}
		}
		for _, fn := range e.remote {
			owner := e.name + "." + fn.Name()
			decls := []string{"Rpc_id_" + e.name + "_remote_" + remName(fn)}
			if fn.Type().(*types.Signature).Params().Len() > 0 {
				decls = append(decls, "rpc_"+e.name+"_remote_"+remName(fn)+"_params")
			}
			for _, d := range decls {
				if err := n.declare(d, owner); err != nil {
					return err
				}
			}
		}
		if err := checkProxy(e); err != nil {
			return err
		}
	}
	return nil
}

// checkProxy checks the methods of Remote_<E>: a server and a remote method
// of the same name (in e or along its chain) would share one proxy method,
// and a proxy method must not shadow the members of net.Remote.
func checkProxy(e *entity) error {
	reserved := map[string]string{}
	for _, r := range proxyReserved {
		reserved[r] = "net.Remote." + r
	}
	if e.base != nil && e.base.listed() {
		reserved["Remote_"+e.base.name] = "the embedded proxy Remote_" + e.base.name
	}
	seen := map[string]string{} // proxy method -> "A.rpc_X"
	kind := map[string]bool{}   // proxy method -> remote
	for _, a := range e.chain() {
		add := func(fn *types.Func, name string, remote bool) error {
			owner := a.name + "." + fn.Name()
			if a == e {
				if r, ok := reserved[name]; ok {
					return fmt.Errorf("%s: proxy method Remote_%s.%s clashes with %s", owner, e.name, name, r)
				}
			}
			if prev, ok := seen[name]; ok && kind[name] != remote {
				return fmt.Errorf("%s: proxy method Remote_%s.%s clashes with %s: a server and a remote method must not share a name", owner, e.name, name, prev)
			}
			seen[name], kind[name] = owner, remote
			return nil
		}
		for _, fn := range a.meth {
			if err := add(fn, srvName(fn), false); err != nil {
				return err
			}
		}
		for _, fn := range a.remote {
			if err := add(fn, remName(fn), true); err != nil {
				return err
			}
		}
	}
	return nil
}

func generatePackage(pkg *packagesPackage) (string, error) {
	entities, err := rpcEntities(pkg.Types)
	if err != nil {
		return "", err
	}
	if len(entities) == 0 {
		return "", nil
	}
	if err := checkForeignBases(entities, pkg.Generating); err != nil {
		return "", err
	}
	if err := declareNames(pkg.Types, entities); err != nil {
		return "", err
	}

	g := &pkgGen{p: newPrinter(pkg.Types), local: pkg.Types}
	// The runtime packages are qualified first so that they keep their
	// names; a user package of the same name gets another alias.
	g.net = g.p.qualify(types.NewPackage(netPath, "gonenet"))
	for _, e := range entities {
		if e.concrete && e.listed() {
			g.ecs = g.p.qualify(types.NewPackage(ecsPath, "ecs"))
			break
		}
	}

	var body strings.Builder
	for _, e := range entities {
		if err := g.entity(&body, e); err != nil {
			return "", err
		}
		if err := g.proxy(&body, e); err != nil {
			return "", err
		}
		g.dispatch(&body, e)
	}
	var table strings.Builder
	for _, e := range entities {
		if !e.concrete {
			continue // an abstract entity cannot be resolved by id
		}
		if err := g.entry(&table, e); err != nil {
			return "", err
		}
	}

	// Before the imports: a result type may add one.
	var reg strings.Builder
	g.codecTypes(&reg, entities)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name)
	g.p.writeImports(&b)
	b.WriteString("// Rpc_SchemaHash is the FNV-64a hash of the rpc schema of this package:\n")
	b.WriteString("// entities, methods, ids, parameter and result types. Ids shift when a\n")
	b.WriteString("// method is added, so peers must be built from the same schema;\n")
	b.WriteString("// Rpc_Register records the hash in the codec, which checks the peer's.\n")
	fmt.Fprintf(&b, "const Rpc_SchemaHash uint64 = %#016x\n\n", schemaHash(entities))
	fmt.Fprintf(&b, "var Rpc_TypeFuncsMap %s.RpcTypeFuncsMap\n\n", g.net)
	fmt.Fprintf(&b, "func Rpc_Register(codec *%s.Codec) %s.RpcTypeFuncsMap {\n", g.net, g.net)
	fmt.Fprintf(&b, "\tcodec.AddSchema(%q, Rpc_SchemaHash)\n", pkg.Types.Path())
	b.WriteString(reg.String())
	fmt.Fprintf(&b, "\tRpc_TypeFuncsMap = %s.RpcTypeFuncsMap{\n", g.net)
	b.WriteString(table.String())
	fmt.Fprintf(&b, "\t}\n\treturn Rpc_TypeFuncsMap\n}\n")
	b.WriteString(body.String())

	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated code: %v\n%s", err, b.String())
	}
	return string(src), nil
}

// codecTypes writes the AddType calls of Rpc_Register: the parameter struct
// and the result type of every rpc method the package declares, so the
// engine can register them with its wire codec. Interface results carry
// their dynamic type, which the engine registers itself.
func (g *pkgGen) codecTypes(b *strings.Builder, entities []*entity) {
	seen := map[string]bool{}
	add := func(t string) {
		if !seen[t] {
			seen[t] = true
			fmt.Fprintf(b, "\t%s.AddType[%s](codec)\n", g.net, t)
		}
	}
	for _, e := range entities {
		if !e.local {
			continue
		}
		for _, m := range e.methods() {
			sig := m.fn.Type().(*types.Signature)
			if sig.Params().Len() > 0 {
				add(m.params(e))
			}
			if sig.Results().Len() == 1 && !types.IsInterface(sig.Results().At(0).Type()) {
				add(g.p.typeString(sig.Results().At(0).Type()))
			}
		}
	}
}

type pkgGen struct {
	p     *printer
	local *types.Package
	net   string // alias of gone.ext/net
	ecs   string // alias of ecs
}

// qual returns the qualifier ("" or "alias.") of the package of e.
func (g *pkgGen) qual(e *entity) string {
	if e.local {
		return ""
	}
	return g.p.qualify(e.typ.Obj().Pkg()) + "."
}

// field is a generated parameter struct field.
type field struct {
	name string // struct field
	arg  string // proxy method argument
	typ  types.Type
}

// paramFields names the parameters of sig: exported, unique struct fields
// and unique proxy arguments (r is the proxy receiver).
func paramFields(sig *types.Signature) []field {
	var out []field
	names := map[string]bool{}
	args := map[string]bool{"r": true}
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		name := fmt.Sprintf("Arg%d", i)
		arg := fmt.Sprintf("arg%d", i)
		if v.Name() != "" && v.Name() != "_" {
			name = exportName(v.Name())
			arg = v.Name()
		}
		if names[name] {
			name = fmt.Sprintf("Arg%d", i)
		}
		for names[name] {
			name += "_"
		}
		for args[arg] {
			arg += "_"
		}
		names[name], args[arg] = true, true
		out = append(out, field{name: name, arg: arg, typ: v.Type()})
	}
	return out
}

func (g *pkgGen) paramsStruct(b *strings.Builder, name string, sig *types.Signature) {
	fmt.Fprintf(b, "\ntype %s struct {\n", name)
	for _, f := range paramFields(sig) {
		fmt.Fprintf(b, "\t%s %s\n", f.name, g.p.typeString(f.typ))
	}
	b.WriteString("}\n")
}

// ids writes the id constants of methods, continuing base (the base's
// _last constant, or "" when the base chain has no such methods). Remote
// ids (neg) count down from -1 (D90).
func (g *pkgGen) ids(b *strings.Builder, prefix string, ms []string, base string, neg bool) {
	if len(ms) == 0 {
		fmt.Fprintf(b, "\nconst %slast = %s\n", prefix, base)
		return
	}
	first := "iota + 1"
	if neg {
		first = "-(iota + 1)"
	}
	if base != "" {
		first += " + " + base
	}
	fmt.Fprintf(b, "\nconst (\n")
	for i, m := range ms {
		if i == 0 {
			fmt.Fprintf(b, "\t%s%s = %s\n", prefix, m, first)
		} else {
			fmt.Fprintf(b, "\t%s%s\n", prefix, m)
		}
	}
	fmt.Fprintf(b, "\t%slast = %s%s\n)\n", prefix, prefix, ms[len(ms)-1])
}

// entity writes the server parameter structs and ids of e.
func (g *pkgGen) entity(b *strings.Builder, e *entity) error {
	if !e.hasRPC {
		return nil
	}
	var ms []string
	for _, fn := range e.meth {
		sig := fn.Type().(*types.Signature)
		if sig.Params().Len() > 0 {
			g.paramsStruct(b, "rpc_"+e.name+"_"+srvName(fn)+"_params", sig)
		}
		ms = append(ms, srvName(fn))
	}
	base := ""
	if e.base != nil && e.base.hasRPC {
		base = g.qual(e.base) + "Rpc_id_" + e.base.name + "_last"
	}
	g.ids(b, "Rpc_id_"+e.name+"_", ms, base, false)
	return nil
}

// dispatch writes Rpc_Dispatch_<E>: the server and remote methods e declares,
// by id, for derived entities of other packages.
func (g *pkgGen) dispatch(b *strings.Builder, e *entity) {
	if !dispatchHelper(e) {
		return
	}
	fmt.Fprintf(b, "\n// Rpc_Dispatch_%s calls the rpc method of %s with the given id on e.\n", e.name, e.name)
	fmt.Fprintf(b, "// Derived entities of other packages dispatch the methods they inherit\n// from %s through it.\n", e.name)
	fmt.Fprintf(b, "func Rpc_Dispatch_%s(e %s, method int, data any) (any, bool) {\n\tswitch method {\n", e.name, e.name)
	for _, m := range e.methods() {
		fmt.Fprintf(b, "\tcase %s:\n", m.id(e))
		g.call(b, "e", m.params(e), m.fn)
	}
	fmt.Fprintf(b, "\t}\n\treturn nil, false\n}\n")
}

// method is a server (rpc_) or remote (rpc_remote_) method of an entity.
type method struct {
	fn     *types.Func
	remote bool
}

func (m method) name() string {
	if m.remote {
		return "remote_" + remName(m.fn)
	}
	return srvName(m.fn)
}

// id is the id constant of m declared by a, unqualified.
func (m method) id(a *entity) string { return "Rpc_id_" + a.name + "_" + m.name() }

// params is the parameter struct of m declared by a.
func (m method) params(a *entity) string { return "rpc_" + a.name + "_" + m.name() + "_params" }

// methods returns the server, then the remote methods e declares: every
// one of them is dispatched (D90).
func (e *entity) methods() []method {
	var out []method
	for _, fn := range e.meth {
		out = append(out, method{fn: fn})
	}
	for _, fn := range e.remote {
		out = append(out, method{fn: fn, remote: true})
	}
	return out
}

// call writes the body that checks data and calls fn on recv.
func (g *pkgGen) call(b *strings.Builder, recv, params string, fn *types.Func) {
	sig := fn.Type().(*types.Signature)
	fields := paramFields(sig)
	if len(fields) > 0 {
		fmt.Fprintf(b, "\t\tparams, ok := data.(%s)\n", params)
		fmt.Fprintf(b, "\t\tif !ok {\n\t\t\treturn nil, false\n\t\t}\n")
	} else {
		fmt.Fprintf(b, "\t\tif data != nil {\n\t\t\treturn nil, false\n\t\t}\n")
	}
	var args []string
	for i, f := range fields {
		arg := "params." + f.name
		if sig.Variadic() && i == len(fields)-1 {
			arg += "..."
		}
		args = append(args, arg)
	}
	call := fmt.Sprintf("%s.%s(%s)", recv, fn.Name(), strings.Join(args, ", "))
	if sig.Results().Len() == 0 {
		fmt.Fprintf(b, "\t\t%s\n\t\treturn nil, true\n", call)
	} else {
		fmt.Fprintf(b, "\t\treturn %s, true\n", call)
	}
}

// path returns the selector path from e to its base a ("Mid.Base").
func path(e, a *entity) []*types.Var {
	var out []*types.Var
	for x := e; x != a; x = x.base {
		out = append(out, x.baseVar)
	}
	return out
}

func pathString(vs []*types.Var) string {
	var s []string
	for _, v := range vs {
		s = append(s, v.Name())
	}
	return strings.Join(s, ".")
}

// entry writes the dispatch table entry of the concrete entity e: the server
// and remote methods of its whole chain under their declaring entity's ids.
func (g *pkgGen) entry(b *strings.Builder, e *entity) error {
	fmt.Fprintf(b, "\t\t_%sType.Id: %s.RpcFuncsMap{\n", e.name, g.net)
	for _, a := range e.chain() {
		q := g.qual(a)
		for _, am := range a.methods() {
			fn := am.fn
			fmt.Fprintf(b, "\t\t\t%s%s: func(id %s.Id, data any) (any, bool) {\n", q, am.id(a), g.ecs)
			fmt.Fprintf(b, "\t\t\t\te, ok := %s.MakeRef[%s](id).Load()\n", g.ecs, e.name)
			fmt.Fprintf(b, "\t\t\t\tif !ok {\n\t\t\t\t\treturn nil, false\n\t\t\t\t}\n")
			vs := path(e, a)
			if a.local {
				// The method is promoted unless e or a closer base
				// shadows its name; then the base is selected.
				recv := "e"
				if obj, _, _ := types.LookupFieldOrMethod(e.typ, true, g.local, fn.Name()); obj != fn {
					recv = "e." + pathString(vs)
				}
				var body strings.Builder
				g.call(&body, recv, am.params(a), fn)
				b.WriteString(indent(body.String(), "\t\t"))
			} else {
				// An rpc method of another package is unexported: call it
				// through the package's dispatch helper.
				if !a.typ.Obj().Exported() {
					return fmt.Errorf("%s.%s: inherited from the unexported entity %s of %s, which cannot be dispatched here", e.name, fn.Name(), a.name, a.typ.Obj().Pkg().Path())
				}
				for _, v := range vs {
					if !v.Exported() && v.Pkg() != g.local {
						return fmt.Errorf("%s.%s: the base %s is reached through the unexported field %s of another package", e.name, fn.Name(), a.name, v.Name())
					}
				}
				fmt.Fprintf(b, "\t\t\t\treturn %sRpc_Dispatch_%s(e.%s, %s%s, data)\n", q, a.name, pathString(vs), q, am.id(a))
			}
			fmt.Fprintf(b, "\t\t\t},\n")
		}
	}
	fmt.Fprintf(b, "\t\t},\n")
	return nil
}

func indent(s, prefix string) string {
	lines := strings.SplitAfter(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "")
}

// proxy writes Remote_<E>, the remote parameter structs and the remote ids
// of e. The proxy embeds the proxy of the base, so inherited methods are
// promoted and send the base's ids.
func (g *pkgGen) proxy(b *strings.Builder, e *entity) error {
	embed := g.net + ".Remote"
	if e.base != nil && e.base.listed() {
		embed = g.qual(e.base) + "Remote_" + e.base.name
	}
	fmt.Fprintf(b, "\n// Remote_%s is the client proxy for %s rpc methods.\n", e.name, e.name)
	fmt.Fprintf(b, "type Remote_%s struct{ %s }\n", e.name, embed)
	method := func(fn *types.Func, name, params, id string) {
		sig := fn.Type().(*types.Signature)
		var args, inits []string
		fields := paramFields(sig)
		for i, f := range fields {
			typ := g.p.typeString(f.typ)
			// A variadic method gets a variadic proxy; inside it the
			// argument is the slice the params field holds (R37).
			if sig.Variadic() && i == len(fields)-1 {
				if s, ok := f.typ.(*types.Slice); ok {
					typ = "..." + g.p.typeString(s.Elem())
				}
			}
			args = append(args, f.arg+" "+typ)
			inits = append(inits, f.name+": "+f.arg)
		}
		data := "nil"
		if len(inits) > 0 {
			data = fmt.Sprintf("%s{%s}", params, strings.Join(inits, ", "))
		}
		fmt.Fprintf(b, "\nfunc (r Remote_%s) %s(%s) (any, error) {\n\treturn r.Remote.Call(%s, %s)\n}\n", e.name, name, strings.Join(args, ", "), id, data)
	}
	for _, fn := range e.meth {
		m := srvName(fn)
		method(fn, m, "rpc_"+e.name+"_"+m+"_params", "Rpc_id_"+e.name+"_"+m)
	}
	if !e.hasRem {
		return nil
	}
	var ms []string
	for _, fn := range e.remote {
		m := remName(fn)
		sig := fn.Type().(*types.Signature)
		if sig.Params().Len() > 0 {
			g.paramsStruct(b, "rpc_"+e.name+"_remote_"+m+"_params", sig)
		}
		method(fn, m, "rpc_"+e.name+"_remote_"+m+"_params", "Rpc_id_"+e.name+"_remote_"+m)
		ms = append(ms, m)
	}
	base := ""
	if e.base != nil && e.base.hasRem {
		base = g.qual(e.base) + "Rpc_id_" + e.base.name + "_remote_last"
	}
	g.ids(b, "Rpc_id_"+e.name+"_remote_", ms, base, true)
	return nil
}

// schemaHash hashes the rpc schema of entities: for every entity, the
// server and remote methods of its chain with their ids, parameter fields and
// result types. Types are written with full package paths.
func schemaHash(entities []*entity) uint64 {
	h := fnv.New64a()
	qual := func(p *types.Package) string { return p.Path() }
	write := func(kind string, e, a *entity, fn *types.Func, id int) {
		sig := fn.Type().(*types.Signature)
		var ps []string
		for _, f := range paramFields(sig) {
			ps = append(ps, f.name+" "+types.TypeString(f.typ, qual))
		}
		if sig.Variadic() {
			ps = append(ps, "...")
		}
		var rs []string
		for i := 0; i < sig.Results().Len(); i++ {
			rs = append(rs, types.TypeString(sig.Results().At(i).Type(), qual))
		}
		fmt.Fprintf(h, "%s %s %s.%s.%s %d (%s) (%s)\n", kind, e.name, a.typ.Obj().Pkg().Path(), a.name, fn.Name(), id,
			strings.Join(ps, ", "), strings.Join(rs, ", "))
	}
	for _, e := range entities {
		for _, a := range e.chain() {
			for i, fn := range a.meth {
				write("server", e, a, fn, a.srvFirst+i+1)
			}
		}
		for _, a := range e.chain() {
			for i, fn := range a.remote {
				write("remote", e, a, fn, -(a.remFirst + i + 1))
			}
		}
	}
	return h.Sum64()
}

// exportName returns an exported field name for the parameter s.
func exportName(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if u := unicode.ToUpper(r); unicode.IsUpper(u) {
		return string(u) + s[size:]
	}
	return "P" + s // _x, or a letter without case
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

// qualify returns the import alias of q, adding the import. An alias is
// unique and does not shadow a declaration of the package.
func (p *printer) qualify(q *types.Package) string {
	if q == nil || q == p.pkg {
		return ""
	}
	if alias, ok := p.imports[q.Path()]; ok {
		return alias
	}
	alias := q.Name()
	for p.aliases[alias] || p.pkg.Scope().Lookup(alias) != nil {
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
