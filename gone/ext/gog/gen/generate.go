// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/types"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type printer struct {
	pkg     *types.Package
	imports map[string]string // import path -> alias
	aliases map[string]bool   // used aliases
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

// generatePackage renders the gog file for one package.
func generatePackage(pkg *toolsPackage, entities []*entity) (string, error) {
	p := newPrinter(pkg.Types)
	components := collectComponents(pkg.Types, entities)
	var body strings.Builder
	for _, ci := range sortedComponents(components) {
		if err := generateComponent(p, &body, ci, components); err != nil {
			return "", err
		}
	}
	inputs := collectInputs(pkg, entities)
	for _, e := range entities {
		if err := generateEntity(p, &body, e, components); err != nil {
			return "", err
		}
		if spec := inputs[e]; spec != nil {
			if err := generateInput(p, &body, e, spec); err != nil {
				return "", err
			}
		}
	}
	if body.Len() == 0 {
		return "", nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name)
	p.writeImports(&b)
	b.WriteString(strings.TrimPrefix(body.String(), "\n"))
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated code: %v\n%s", err, b.String())
	}
	return string(src), nil
}

// toolsPackage is a tiny alias so the generator does not leak the SDK's
// package type into its model.
type toolsPackage struct {
	Name      string
	Types     *types.Package
	TypesInfo *types.Info
	Syntax    []*ast.File
}

func generateEntity(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	// User methods win. The materialized view does not contain our previous
	// output, so a method here is the user's.
	hasInit, err := generateLifecycle(p, b, e, components)
	if err != nil {
		return err
	}
	if e.storage != nil {
		if err := generateConstructor(p, b, e, hasInit, components); err != nil {
			return err
		}
	}
	return nil
}

func generateLifecycle(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) (hasInit bool, err error) {
	methods := []struct {
		name, before, after string
	}{
		{"Init", "BeforeInit", "AfterInit"},
		{"Prepare", "BeforePrepare", "AfterPrepare"},
		{"Defer", "BeforeDefer", "AfterDefer"},
	}
	for _, m := range methods {
		if hasOwnMethod(e.typ, m.name) {
			if m.name == "Init" {
				hasInit = true
			}
			continue
		}
		var body strings.Builder
		has := false
		// Hooks on this entity only: a base method, if declared, runs its own
		// hooks; promoted hooks would run twice.
		if hasOwnMethod(e.typ, m.before) {
			fmt.Fprintf(&body, "\te.%s()\n", m.before)
			has = true
		}
		// prepare overrides from the embedded base tag and from this
		// entity's own field tags; a field override replaces Prepare().
		prepares := map[string]string{}
		for k, v := range e.prepare {
			prepares[k] = v
		}
		for _, f := range e.fields {
			if m := parsePrepare(f.tag); m != nil {
				for k, v := range m {
					prepares[k] = v
				}
			}
		}
		baseHandled := false
		if e.base != nil {
			if fn := ownMethod(e.base, m.name); fn != nil {
				if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
					return false, fmt.Errorf("%s: base %s.%s has parameters; call it explicitly", e.name, e.base.Obj().Name(), m.name)
				}
				fmt.Fprintf(&body, "\te.%s.%s()\n", e.baseField, m.name)
				baseHandled = true
				has = true
			}
		}
		for _, f := range e.fields {
			if baseHandled && f.owner != e.typ {
				// The declared base method owns its fields.
				continue
			}
			if m.name == "Prepare" && prepares[f.name] != "" {
				if call, ok := componentPrepareCall(prepares[f.name], f, components); ok {
					body.WriteString(call)
					has = true
					continue
				}
			}
			call, ok := componentCall(p, e, f, m.name, "", components)
			if !ok {
				continue
			}
			body.WriteString(call)
			has = true
		}
		if hasOwnMethod(e.typ, m.after) {
			fmt.Fprintf(&body, "\te.%s()\n", m.after)
			has = true
		}
		if !has {
			continue
		}
		fmt.Fprintf(b, "\nfunc (e %s) %s() {\n%s}\n", e.name, m.name, body.String())
		if m.name == "Init" {
			hasInit = true
		}
	}
	return hasInit, nil
}

// componentCall renders a call to a component method. It returns false when
// the field is not a component or has no such method.
func componentCall(_ *printer, e *entity, f *field, method, override string, components map[*types.Named]*componentInfo) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	if method == "Init" {
		if _, isNew := gogTag(f.tag); isNew {
			// Construct owns a gog:"new" component; calling Init here too
			// would initialize it twice.
			return "", false
		}
	}
	name := method
	if override != "" {
		name = override
	}
	if ci := components[c]; ci != nil {
		switch method {
		case "Init":
			if !ci.hasInit || len(ci.initParams) != 0 {
				return "", false
			}
		case "Prepare":
			if !ci.hasPrepare {
				return "", false
			}
		case "Defer":
			if !ci.hasDefer {
				return "", false
			}
		}
	} else {
		if !hasMethod(c, name) {
			return "", false
		}
		fn := methodOf(c, name)
		if fn == nil {
			return "", false
		}
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
			// Init(args) belongs to Construct, not to the no-argument pass.
			return "", false
		}
	}
	access := "e." + f.name
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif %s != nil {\n\t\t%s.%s()\n\t}\n", access, access, name), true
	}
	return fmt.Sprintf("\t%s.%s()\n", access, name), true
}

// componentPrepareCall renders a prepare override such as
// `prepare: { Layer: 'Named(LayerUI)' }` -> e.Layer.PrepareNamed(LayerUI).
func componentPrepareCall(expr string, f *field, components map[*types.Named]*componentInfo) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	method := "Prepare" + strings.ReplaceAll(expr, "@", "e")
	name := method
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = name[:i]
	}
	if ownMethod(c, name) == nil && components[c] == nil {
		return "", false
	}
	if components[c] != nil && ownMethod(c, name) == nil {
		return "", false
	}
	call := "e." + f.name + "." + method
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif e.%s != nil {\n\t\t%s\n\t}\n", f.name, call), true
	}
	return "\t" + call + "\n", true
}

// ownMethod returns a method declared on named itself, not promoted.
func ownMethod(named *types.Named, name string) *types.Func {
	for i := 0; i < named.NumMethods(); i++ {
		if fn := named.Method(i); fn.Name() == name {
			return fn
		}
	}
	return nil
}

// methodOf returns the method or promoted method with name.
func methodOf(t types.Type, name string) *types.Func {
	if sel := types.NewMethodSet(t).Lookup(nil, name); sel != nil {
		return sel.Obj().(*types.Func)
	}
	if _, ok := t.(*types.Pointer); !ok {
		if sel := types.NewMethodSet(types.NewPointer(t)).Lookup(nil, name); sel != nil {
			return sel.Obj().(*types.Func)
		}
	}
	return nil
}

// param is one parameter of Construct/New.
type param struct {
	name string
	typ  types.Type
}

// generateConstructor renders Construct and NewX for a concrete entity.
func generateConstructor(p *printer, b *strings.Builder, e *entity, hasInit bool, components map[*types.Named]*componentInfo) error {
	var params []param
	var construct strings.Builder
	seen := map[string]types.Type{}
	baseHandled := false

	if e.base != nil && e.baseNewExpr != "" {
		// The embedded base is constructed as a unit; its fields are not
		// flattened into this constructor.
		fmt.Fprintf(&construct, "\te.%s.Construct(%s)\n", e.baseField, resolveExpr(e.baseNewExpr))
		baseHandled = true
	}

	for _, f := range e.fields {
		if baseHandled && f.owner != e.typ {
			continue
		}
		value, isNew := gogTag(f.tag)
		if !isNew {
			continue
		}
		expr, paramName := newSpec(value)

		c := component(f.typ)
		if c != nil {
			ci := components[c]
			var initParams []param
			if ci != nil {
				if !ci.hasInit {
					// Make already allocates the component. A component with
					// no Init has nothing to construct; the tag is a no-op.
					continue
				}
				initParams = ci.initParams
			} else {
				fn := methodOf(c, "Init")
				if fn == nil {
					if expr != "" {
						return fmt.Errorf("%s.%s: gog new expression requires %s.Init", e.name, f.name, c.Obj().Name())
					}
					continue
				}
				sig, ok := fn.Type().(*types.Signature)
				if !ok {
					return fmt.Errorf("%s.%s: %s.Init is not a function", e.name, f.name, c.Obj().Name())
				}
				for i := 0; i < sig.Params().Len(); i++ {
					v := sig.Params().At(i)
					initParams = append(initParams, param{name: safeParamName(v.Name(), i), typ: v.Type()})
				}
			}
			var args []string
			if len(initParams) == 0 {
				// Init() with no arguments.
			} else if expr != "" {
				if len(initParams) != 1 {
					return fmt.Errorf("%s.%s: gog new expression requires a one-parameter Init", e.name, f.name)
				}
				args = append(args, resolveExpr(expr))
			} else if paramName != "" && isSimpleParamName(paramName) && len(initParams) == 1 {
				// `gog:"new: drawCall"` names the entity parameter.
				pname := safeParamName(paramName, 0)
				typ := initParams[0].typ
				if old, ok := seen[pname]; ok {
					if !types.Identical(old, typ) {
						return fmt.Errorf("%s: parameter %q has conflicting types", e.name, pname)
					}
				} else {
					seen[pname] = typ
					params = append(params, param{name: pname, typ: typ})
				}
				args = append(args, pname)
			} else {
				for i, ip := range initParams {
					name := ip.name
					if old, ok := seen[name]; ok {
						if !types.Identical(old, ip.typ) {
							return fmt.Errorf("%s: parameter %q has conflicting types", e.name, name)
						}
					} else {
						seen[name] = ip.typ
						params = append(params, param{name: name, typ: ip.typ})
					}
					arg := name
					if i == len(initParams)-1 && isVariadicInit(c, ci) {
						arg += "..."
					}
					args = append(args, arg)
				}
			}
			fmt.Fprintf(&construct, "\te.%s.Init(%s)\n", f.name, strings.Join(args, ", "))
			continue
		}

		// Ref, slice, scalar: pass it as a parameter and assign.
		name := safeParamName(lowerFirst(f.name), 0)
		if expr != "" {
			fmt.Fprintf(&construct, "\te.%s = %s\n", f.name, resolveExpr(expr))
			continue
		}
		if old, ok := seen[name]; ok {
			if !types.Identical(old, f.typ) {
				return fmt.Errorf("%s: parameter %q has conflicting types", e.name, name)
			}
		} else {
			seen[name] = f.typ
			params = append(params, param{name: name, typ: f.typ})
		}
		fmt.Fprintf(&construct, "\te.%s = %s\n", f.name, name)
	}
	// Construct is only meaningful when there is work to do.
	constructExists := hasOwnMethod(e.typ, "Construct") || construct.Len() > 0
	if construct.Len() > 0 && !hasOwnMethod(e.typ, "Construct") {
		fmt.Fprintf(b, "\nfunc (e %s) Construct(%s) %s {\n%s\treturn e\n}\n",
			e.name, paramList(p, params), e.name, construct.String())
	}

	// NewX(storage, params...) mirrors mengine's gog: Make, Construct, Init.
	// A user Init with parameters is a different lifecycle contract; do not
	// generate a constructor that would call it without arguments.
	if fn := ownMethod(e.typ, "Init"); fn != nil {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
			return nil
		}
	}
	newName := "New" + e.name
	if p.pkg.Scope().Lookup(newName) != nil {
		return nil
	}
	args := make([]string, len(params))
	for i, prm := range params {
		args[i] = prm.name
	}
	if len(params) > 0 {
		fmt.Fprintf(b, "\nfunc %s(s *%s, %s) %s {\n\te := s.Make()\n",
			newName, p.typeString(e.storage), paramList(p, params), e.name)
	} else {
		fmt.Fprintf(b, "\nfunc %s(s *%s) %s {\n\te := s.Make()\n",
			newName, p.typeString(e.storage), e.name)
	}
	if constructExists {
		fmt.Fprintf(b, "\te = e.Construct(%s)\n", strings.Join(args, ", "))
	}
	if hasInit {
		b.WriteString("\te.Init()\n")
	}
	b.WriteString("\treturn e\n}\n")
	return nil
}

func paramList(p *printer, params []param) string {
	if len(params) == 0 {
		return ""
	}
	parts := make([]string, len(params))
	for i, prm := range params {
		parts[i] = prm.name + " " + p.typeString(prm.typ)
	}
	return strings.Join(parts, ", ")
}

// resolveExpr turns the gog tag syntax into Go: @ is the entity, @.X is a
// field of it, and #value is an expression written literally (a global or a
// call, which would otherwise be read as a parameter name).
func resolveExpr(expr string) string {
	expr = strings.TrimSpace(expr)
	switch {
	case expr == "@":
		return "e"
	case strings.HasPrefix(expr, "@."):
		return "e" + expr[1:]
	case strings.HasPrefix(expr, "#"):
		return strings.TrimSpace(expr[1:])
	default:
		return expr
	}
}

// safeParamName avoids shadowing the receivers of the generated methods:
// Construct has receiver e, NewX has parameter s. A component Init may name
// its parameter either, which would make the body refer to the parameter
// instead of the entity or the storage.
func safeParamName(name string, i int) string {
	if name == "" || name == "_" {
		return fmt.Sprintf("arg%d", i)
	}
	switch name {
	case "e", "s":
		return name + "_"
	}
	return name
}

// isSimpleParamName reports an identifier that can be used as a parameter
// name in a gog tag (as opposed to an expression or @self reference).
func isSimpleParamName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func isVariadicInit(c *types.Named, ci *componentInfo) bool {
	var fn *types.Func
	if ci != nil && ci.initUser != nil {
		fn = ci.initUser
	} else if fn = methodOf(c, "Init"); fn != nil {
		// user method
	} else {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Variadic()
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}
