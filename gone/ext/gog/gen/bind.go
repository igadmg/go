// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"gone.ext/internal/codegen"
	"gone.ext/sdk"
)

// arg is one argument of a generated call: a parameter of the generated
// method, or an expression from a gog tag.
type arg struct {
	param    string // parameter name, or ""
	expr     string // Go expression when param is ""
	variadic bool   // the parameter is passed on as name...
	rs       bool   // the reentry set of the pass
}

func (a arg) String() string {
	if a.rs {
		return "rs"
	}
	if a.param == "" {
		return a.expr
	}
	if a.variadic {
		return a.param + "..."
	}
	return a.param
}

// localName returns the parameter as the user knows it: one of a generated
// method of another package has the prefix of the generator.
func (a arg) localName() string { return strings.TrimPrefix(a.param, sdk.LocalPrefix(Name)) }

func joinArgs(args []arg) string {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = a.String()
	}
	return strings.Join(parts, ", ")
}

// bindNew applies a `new` spec to the parameters of a target (a component's
// InitPersistent then InitTransient, an owned entity's Init, a base entity's
// InitPersistent). It returns the arguments of the call and
// the parameters the caller must expose in its own signature.
//
// A parameter is bound by its target field (the map form), else by the next
// positional value, else it keeps its name. A value that is an expression is
// passed as is and not exposed; any other value renames the parameter. The
// values that bind no parameter are returned in left (leftoverError).
//
// An exposed parameter sets field, the member it is bound for, so the map
// form one level up names that member. An empty field keeps the target's
// own: an embedded base component's parameters set fields promoted from it,
// and the map form names them as Go does (`layerTerrain`, not `MapView`).
func bindNew(spec newSpec, target []param, field string) (args []arg, exposed []param, left []string) {
	used := map[string]bool{}
	positional := spec.positional
	for i, tp := range target {
		v, ok := "", false
		for _, key := range []string{tp.field, tp.name} {
			if v, ok = spec.keyed[key]; ok {
				used[key] = true
				break
			}
		}
		if !ok && len(positional) > 0 {
			v, ok = positional[0], true
			positional = positional[1:]
		}
		if ok && isExprValue(v) {
			args = append(args, arg{expr: resolveExpr(v)})
			continue
		}
		name := tp.name
		if ok {
			name = v
		}
		name = safeParamName(name, i)
		pf := field
		if pf == "" {
			pf = tp.field
		}
		exposed = append(exposed, param{name: name, typ: tp.typ, field: pf, variadic: tp.variadic})
		args = append(args, arg{param: name, variadic: tp.variadic})
	}
	for _, v := range positional {
		left = append(left, unmarkNames(v))
	}
	for _, k := range spec.keys {
		if !used[k] {
			left = append(left, k+": "+unmarkNames(spec.keyed[k]))
		}
	}
	return args, exposed, left
}

// leftoverError reports the values of a `new` tag that bind no parameter of
// target.
func leftoverError(pos token.Pos, where string, left []string, target []param) error {
	has := "it has none"
	if len(target) != 0 {
		names := make([]string, len(target))
		for i, tp := range target {
			names[i] = tp.name
		}
		has = "it has " + strings.Join(names, ", ")
	}
	return codegen.Errorf(pos, "%s: gog new: no parameter for %s (%s)", where, strings.Join(left, "; "), has)
}

// mergeParams adds params to dst. Parameters with the same name are one
// parameter shared by every call that uses it, as in gogen-gog; their types
// must agree.
func mergeParams(pos token.Pos, where string, dst *[]param, params []param) error {
	for _, p := range params {
		dup := false
		for _, q := range *dst {
			if q.name != p.name {
				continue
			}
			if !types.Identical(q.typ, p.typ) || q.variadic != p.variadic {
				return codegen.Errorf(pos, "%s: parameter %q has conflicting types %s and %s", where, p.name, q.typ, p.typ)
			}
			dup = true
			break
		}
		if !dup {
			*dst = append(*dst, p)
		}
	}
	return nil
}

// isGenerated reports whether gog wrote the lifecycle pass fn, of a package
// it is imported from: the names of its parameters have the prefix of the
// generator (D70). The generated methods of the package itself are not in
// the materialized view.
func isGenerated(fn *types.Func) bool {
	params := fn.Signature().Params()
	return params.Len() != 0 && strings.HasPrefix(params.At(0).Name(), sdk.LocalPrefix(Name))
}

// signatureParams returns the parameters of a method. A parameter's target
// field is its own name: the map form of `new` can bind it by name.
func signatureParams(fn *types.Func) []param {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil
	}
	// A name that cannot stay gives way to those that can.
	names := codegen.LocalNames()
	for v := range sig.Params().Variables() {
		if safeParamName(v.Name(), 0) == v.Name() {
			names.Take(v.Name(), v.Name())
		}
	}
	var out []param
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		name := safeParamName(v.Name(), i)
		if name != v.Name() {
			name = names.Fresh("", name, "_")
		}
		out = append(out, param{
			name:     name,
			typ:      v.Type(),
			field:    v.Name(),
			variadic: sig.Variadic() && i == sig.Params().Len()-1,
		})
	}
	return out
}

// callKind is what a construction step does with a field.
type callKind int

const (
	callInit         callKind = iota // e.F.Init(args): a user Init of a component
	callAssign                       // e.F = arg
	callOwnedInit                    // x, ok := e.F.<expr>(); x.Init(ecs.ReentrySet{}, args)
	callMethod                       // e.F.<method>(args): a lifecycle method of a member
	callAllocOwned                   // e.F = a ref to X.GogAllocate(<expr>) when e.F is null
	callReleaseOwned                 // release the entities e.F owns
	callSleepOwned                   // e.F.Store(): the owned entities sleep with their owner
	callWakeOwned                    // e.F.Restore(): and wake with it
	callRaw                          // expr: steps rendered already (override.go)
	callZero                         // e.F = its zero value
	callAllocNested                  // only the allocation (call.alloc): a nested component with nothing to initialize
)

// call is one lifecycle step of an entity or component.
type call struct {
	kind     callKind
	field    string
	method   string // callMethod
	args     []arg
	expr     string       // getter (callOwnedInit), world (callAllocOwned)
	owned    ownedRef     // callAllocOwned, callReleaseOwned
	zeroOf   types.Type   // callZero: the field's type
	alloc    *types.Named // component to allocate when the field is a nil pointer
	nilCheck bool         // call only when the field is not nil

	// where and pos are the member that the step initializes, for errors.
	where string
	pos   token.Pos

	transient bool // a step of the transient part
	cons      bool // the construction pass (ConstructPersistent, ConstructTransient)
}

// paramArg returns the first argument that is a parameter, or nil.
func (c call) paramArg() *arg {
	if i := slices.IndexFunc(c.args, func(a arg) bool { return a.param != "" }); i >= 0 {
		return &c.args[i]
	}
	return nil
}

func (c call) render(p *printer, b *strings.Builder) {
	if c.alloc != nil {
		fmt.Fprintf(b, "\tif e.%s == nil {\n\t\te.%s = new(%s)\n\t}\n", c.field, c.field, p.TypeString(c.alloc))
	}
	switch c.kind {
	case callInit:
		fmt.Fprintf(b, "\te.%s.Init(%s)\n", c.field, joinArgs(c.args))
	case callAssign:
		fmt.Fprintf(b, "\te.%s = %s\n", c.field, joinArgs(c.args))
	case callOwnedInit:
		// An owned entity starts a pass of its own, as in gogen-gog. The
		// arguments may be parameters named x and ok: the locals are not (R50).
		args := c.owned.ecsName(p, "ReentrySet") + "{}"
		if len(c.args) != 0 {
			args += ", " + joinArgs(c.args)
		}
		names := argNames(c.args)
		x, ok := names.Fresh("_", "_x", ""), names.Fresh("_", "_ok", "")
		fmt.Fprintf(b, "\tif %s, %s := e.%s.%s(); %s {\n\t\t%s.Init(%s)\n\t}\n", x, ok, c.field, c.expr, ok, x, args)
	case callMethod:
		if c.nilCheck {
			fmt.Fprintf(b, "\tif e.%s != nil {\n\t\te.%s.%s(%s)\n\t}\n", c.field, c.field, c.method, joinArgs(c.args))
		} else {
			fmt.Fprintf(b, "\te.%s.%s(%s)\n", c.field, c.method, joinArgs(c.args))
		}
	case callAllocOwned:
		fmt.Fprintf(b, "\tif e.%s.Id.IsNull() {\n\t\te.%s = %s\n\t}\n", c.field, c.field, c.owned.allocExpr(p, c.expr))
	case callReleaseOwned:
		// c.field may be a path into a component (ownPart).
		f := *c.owned.field
		f.name = c.field
		s, _ := ownedRefDispose(p, &f)
		b.WriteString(s)
	case callSleepOwned, callWakeOwned:
		m := "Store"
		if c.kind == callWakeOwned {
			m = "Restore"
		}
		if c.owned.slice {
			fmt.Fprintf(b, "\tfor i := range e.%s {\n\t\te.%s[i].%s()\n\t}\n", c.field, c.field, m)
		} else {
			fmt.Fprintf(b, "\te.%s.%s()\n", c.field, m)
		}
	case callRaw:
		b.WriteString(c.expr)
	case callZero:
		if c.nilCheck {
			// A component held by pointer: clear what it points to.
			fmt.Fprintf(b, "\tif e.%s != nil {\n\t\t*e.%s = %s\n\t}\n", c.field, c.field, zeroValue(p, c.zeroOf))
		} else {
			fmt.Fprintf(b, "\te.%s = %s\n", c.field, zeroValue(p, c.zeroOf))
		}
	}
}

func renderCalls(p *printer, b *strings.Builder, calls []call) {
	for i := 0; i < len(calls); i++ {
		c := calls[i]
		// A component's Dispose and its clearing share one nil check.
		if i+1 < len(calls) && c.kind == callMethod && c.nilCheck && c.alloc == nil {
			if z := calls[i+1]; z.kind == callZero && z.nilCheck && z.field == c.field {
				fmt.Fprintf(b, "\tif e.%s != nil {\n\t\te.%s.%s(%s)\n\t\t*e.%s = %s\n\t}\n",
					c.field, c.field, c.method, joinArgs(c.args), c.field, zeroValue(p, z.zeroOf))
				i++
				continue
			}
		}
		c.render(p, b)
	}
}

// memberInitCalls plans the initialization of one gog:"new" member of an
// entity or a component: InitPersistent (and InitTransient) of a component,
// Init of an owned entity, or an assignment. The steps are marked transient
// by the member's mode. It returns the parameters the steps expose.
func memberInitCalls(pkg *types.Package, where string, f *field, spec newSpec, components map[*types.Named]*componentInfo, mode memberMode, allocNested bool) ([]call, []param, error) {
	if o, ok := ownedRefOf(f); ok && !o.slice {
		cl, exposed, ok, err := ownedInitCall(pkg, where, o, components)
		if err != nil || !ok {
			return nil, nil, err
		}
		cl.transient = mode == modeFullT
		return []call{cl}, exposed, nil
	}
	if c := memberComponent(f); c != nil {
		cp := partsOf(c, components)
		if cp.err != nil {
			return nil, nil, cp.err
		}
		if cp.initPCall == "" && !cp.hasInitT {
			if _, isPtr := types.Unalias(f.typ).(*types.Pointer); isPtr || f.embedded {
				if len(spec.positional) > 0 || len(spec.keys) > 0 {
					return nil, nil, codegen.Errorf(f.pos, "%s: gog new values need %s.InitPersistent", where, c.Obj().Name())
				}
				if allocNested && !cp.consP && !cp.consT {
					// No pass of the component runs that would allocate it.
					return []call{{kind: callAllocNested, field: f.name, alloc: c, transient: mode == modeFullT}}, nil, nil
				}
				// Make allocates a pointer component, and one without Init
				// has nothing to initialize.
				return nil, nil, nil
			}
			// A non-embedded value member is already in place and has no
			// Init to bind: gog:"new" passes the whole value to it, as it
			// does for a plain field.
		} else {
			// The values bind InitPersistent's parameters, then InitTransient's.
			var target []param
			np := 0
			if cp.initPCall != "" {
				target = append(target, cp.initParams...)
				np = len(cp.initParams)
			}
			if cp.hasInitT {
				target = append(target, cp.initTParams...)
			}
			exposeAs := f.name
			if f.embedded {
				exposeAs = "" // promoted: the base's parameters keep their fields
			}
			args, exposed, left := bindNew(spec, target, exposeAs)
			if left != nil {
				return nil, nil, leftoverError(f.pos, where, left, target)
			}
			var calls []call
			switch cp.initPCall {
			case "InitPersistent":
				pargs := append([]arg{{rs: true}}, args[:np]...)
				calls = append(calls, call{kind: callMethod, field: f.name, method: "InitPersistent", args: pargs, transient: mode == modeFullT})
			case "Init":
				calls = append(calls, call{kind: callInit, field: f.name, args: args[:np], transient: mode == modeFullT})
			}
			if cp.hasInitT {
				targs := append([]arg{{rs: true}}, args[np:]...)
				calls = append(calls, call{kind: callMethod, field: f.name, method: "InitTransient", args: targs, transient: mode != modeFullP})
			}
			if allocNested {
				setAlloc(calls, c)
			}
			return calls, exposed, nil
		}
	}
	target := []param{{name: safeParamName(lowerFirst(f.name), 0), typ: f.typ, field: f.name}}
	args, exposed, left := bindNew(spec, target, f.name)
	if left != nil {
		return nil, nil, leftoverError(f.pos, where, left, target)
	}
	return []call{{kind: callAssign, field: f.name, args: args, transient: mode == modeFullT}}, exposed, nil
}

// entityPlan returns the construction steps and parameters of an entity:
// its base first, then its own fields. A step is marked transient when its
// member is (transient.go); the caller renders the passes in order.
//
// The passes of the embedded base are called when the base declares them (a
// user method, or the generated one of a base in another package, which is
// in the export data); the base's `new` tag binds InitPersistent's
// parameters. Otherwise the base's fields are handled inline (the generated
// methods of a base in this package are not in the materialized view), and
// the tag binds the parameters the base itself would expose. A field the
// entity overrides is handled by the entity, not by the base.
func entityPlan(pkg *types.Package, named *types.Named, components map[*types.Named]*componentInfo, seen map[*types.Named]bool) ([]call, []param, error) {
	if seen[named] {
		return nil, nil, codegen.Errorf(named.Obj().Pos(), "%s: cyclic entity inheritance", named.Obj().Name())
	}
	seen[named] = true
	defer delete(seen, named)

	st := named.Underlying().(*types.Struct)
	name := named.Obj().Name()
	own := map[string]bool{}
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); !f.Embedded() || !isEntityType(f.Type()) {
			own[f.Name()] = true
		}
	}

	entTransient := isTransientType(named)
	// An InitTransient of the user binds what the base leaves unbound.
	userInitT := false
	if fn := ownMethod(named, "InitTransient"); fn != nil {
		userInitT = !isGenerated(fn)
	}
	var calls []call       // the base
	var cons, inits []call // own fields
	var params []param
	baseDone := false
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		where := name + "." + f.Name()
		spec, err := newSpecOf(st.Tag(i), f.Pos())
		if err != nil {
			return nil, nil, codegen.Errorf(f.Pos(), "%s: %v", where, err)
		}
		if f.Embedded() && isEntityType(f.Type()) {
			if baseDone {
				continue
			}
			baseDone = true
			base := f.Type().(*types.Named)
			// A transient base is built whole in the transient part.
			baseT := !entTransient && (codegen.EcsTagHas(st.Tag(i), "transient") || isTransientType(base))
			// The base's passes, in the base's own frame. A pass the base
			// declares (a user method, or the generated one of a base in
			// another package) is called; the others are inlined.
			declared := map[string]*types.Func{}
			for _, pass := range entityPasses {
				if fn := ownMethod(base, pass); fn != nil {
					declared[pass] = fn
				}
			}
			inline, bparams, err := entityPlan(pkg, base, components, seen)
			if err != nil {
				return nil, nil, err
			}
			var bcalls, unbound []call
			for _, bc := range inline {
				if own[bc.field] {
					continue // an own field overrides the base's
				}
				if base.Obj().Pkg() != pkg && bc.where != "" {
					// An error is about the tag here, not about the base.
					bc.where, bc.pos = fmt.Sprintf("%s (%s)", where, bc.where), f.Pos()
				}
				switch fn := declared[passOf(bc)]; {
				case fn == nil:
					bcalls = append(bcalls, bc)
				case fn.Name() == "InitTransient" && bc.paramArg() != nil && isGenerated(fn) && !userInitT:
					// The generated pass left it out (generateConstructor).
					if !token.IsExported(bc.field) {
						return nil, nil, codegen.Errorf(bc.pos, "%s: gog new: %s is a parameter, but the member is transient and not exported: only package %s can initialize it. Use an expression there",
							bc.where, bc.paramArg().localName(), base.Obj().Pkg().Name())
					}
					unbound = append(unbound, bc)
				}
			}
			target := bparams
			if fn := declared["InitPersistent"]; fn != nil {
				target = nil
				if ps := signatureParams(fn); len(ps) > 0 {
					target = ps[1:]
				}
			}
			args, exposed, left := bindNew(spec, target, f.Name())
			// The values of an abstract member's parameters bind nothing
			// here: the member is initialized where a subclass declares it.
			if left != nil && !hasAbstractField(base) {
				return nil, nil, leftoverError(f.Pos(), where, left, target)
			}
			rsArg := []arg{{rs: true}}
			for _, pass := range entityPasses {
				if declared[pass] == nil {
					continue
				}
				cl := call{kind: callMethod, field: f.Name(), method: pass, args: rsArg,
					cons: strings.HasPrefix(pass, "Construct"), transient: strings.HasSuffix(pass, "Transient")}
				if pass == "InitPersistent" {
					cl.args = append(append([]arg(nil), rsArg...), args...)
				}
				bcalls = append(bcalls, cl)
			}
			bcalls = append(bcalls, unbound...)
			sub := map[string]arg{}
			// A generated InitPersistent has all the parameters of the plan.
			if fn := declared["InitPersistent"]; fn == nil || isGenerated(fn) && len(args) == len(bparams) {
				for j, bp := range bparams {
					sub[bp.name] = args[j]
				}
			}
			used := map[string]bool{}
			for _, a := range args {
				if declared["InitPersistent"] != nil && a.param != "" {
					used[a.param] = true
				}
			}
			for _, bc := range bcalls {
				switch {
				case entTransient:
					bc.transient = false
				case baseT:
					bc.transient = true
				}
				if bc.field == f.Name() {
					calls = append(calls, bc)
					continue
				}
				for k, a := range bc.args {
					if a.param == "" {
						continue
					}
					if s, ok := sub[a.param]; ok {
						s.variadic = a.variadic && s.param != ""
						bc.args[k] = s
						if s.param != "" {
							used[s.param] = true
						}
					}
				}
				calls = append(calls, bc)
			}
			var keep []param
			for _, ep := range exposed {
				if used[ep.name] {
					keep = append(keep, ep)
				}
			}
			if err := mergeParams(f.Pos(), name, &params, keep); err != nil {
				return nil, nil, err
			}
			continue
		}
		switch f.Name() {
		case "MetaTag", "Archetype", "":
			continue
		}
		fd := &field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), pos: f.Pos(), owner: named}
		if isAbstractField(fd) {
			continue // the subclass's override has it
		}
		mode := memberModeOf(entTransient, fd)
		// Owned entities live in the world of this entity. Entity fields
		// are allocated by the storage.
		cons = append(cons, memberConsCalls(fd, mode, components, "e.Id.GetWorld()", false, false)...)
		if !spec.present {
			continue
		}
		if isComputed(fd) {
			return nil, nil, codegen.Errorf(f.Pos(), "%s: gog new: the field is computed, there is nothing to initialize (D131)", where)
		}
		cl, exposed, err := memberInitCalls(pkg, where, fd, spec, components, mode, false)
		if err != nil {
			return nil, nil, err
		}
		for j := range cl {
			cl[j].where, cl[j].pos = where, f.Pos()
		}
		inits = append(inits, cl...)
		if err := mergeParams(f.Pos(), name, &params, exposed); err != nil {
			return nil, nil, err
		}
	}
	calls = append(calls, cons...)
	calls = append(calls, inits...)
	// Calls are rebuilt per entity; copy the args so a substitution in a
	// derived entity never changes the plan of its base.
	for i := range calls {
		calls[i].args = append([]arg(nil), calls[i].args...)
	}
	return calls, params, nil
}

// entityPasses are the lifecycle passes of an entity, as in gogen-gog:
// Construct() runs the construction ones, Init(rs, params) the others, and
// ecs.Ref.Restore the transient ones.
var entityPasses = []string{"ConstructPersistent", "ConstructTransient", "InitPersistent", "InitTransient"}

// passOf returns the pass a step belongs to.
func passOf(c call) string {
	switch {
	case c.cons && c.transient:
		return "ConstructTransient"
	case c.cons:
		return "ConstructPersistent"
	case c.transient:
		return "InitTransient"
	}
	return "InitPersistent"
}

// isEntityType reports an embedded base entity.
func isEntityType(t types.Type) bool {
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	st, ok := named.Underlying().(*types.Struct)
	return ok && codegen.IsEntity(st)
}

// zeroValue renders the zero value of t.
func zeroValue(p *printer, t types.Type) string {
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Signature, *types.Map, *types.Slice, *types.Chan, *types.Interface:
		return "nil"
	case *types.Struct, *types.Array:
		return p.TypeString(t) + "{}"
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return "false"
		case u.Info()&types.IsString != 0:
			if _, named := types.Unalias(t).(*types.Named); named {
				return p.TypeString(t) + `("")`
			}
			return `""`
		case u.Info()&types.IsNumeric != 0:
			if _, named := types.Unalias(t).(*types.Named); named {
				return p.TypeString(t) + "(0)"
			}
			return "0"
		}
	}
	return "*new(" + p.TypeString(t) + ")"
}
