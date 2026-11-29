// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// goneProcess is the single integration point between the compiler and the
// GONE front-end.
//
// It runs on the already parsed syntax tree, before types2. For a package that
// uses neither GONE declarations nor annotations, NewPlan returns an empty
// plan and this function returns without doing anything.
//
// M0: the plan is built and Lower/Generate are called, but both are no-ops.
// This gives us a compiled, tested integration point without changing
// compiler output. M2 will add the shallow type check and the type oracle
// here:
//
//	if plan.NeedsTypes() {
//		oracle := goneShallowCheck(m, files)
//		plan.Generate(oracle, sink)
//	} else {
//		plan.Generate(nil, sink)
//	}
//
// The call site is marked with the hook comment in noder.go, next to
// LoadPackage's call to unified.
func goneProcess(m *posMap, noders []*noder) {
	if !gone.Enabled() {
		return
	}

	files := make([]*syntax.File, 0, len(noders))
	for _, p := range noders {
		if p.file != nil {
			files = append(files, p.file)
		}
	}

	plan := gone.NewPlan(files)
	if plan.Empty() {
		return
	}

	sink := goneSink{m: m}

	// The schema describes the source declarations, before lowering adds
	// runtime marker fields.
	if dir := base.Flag.GoneDumpSchema; dir != "" {
		if err := gone.WriteSchema(plan, dir, base.Ctxt.Pkgpath); err != nil {
			sink.Errorf(syntax.Pos{}, "writing GONE schema: %v", err)
		}
	}

	plan.Lower(sink)
	plan.Generate(nil, sink)

	if dir := base.Flag.GoneDumpGen; dir != "" {
		if err := gone.WritePackage(plan.Files, dir, base.Ctxt.Pkgpath); err != nil {
			sink.Errorf(syntax.Pos{}, "writing lowered GONE package: %v", err)
		}
	}
}

// goneSink maps syntax positions to compiler positions and reports GONE
// diagnostics through the usual compiler error path.
type goneSink struct {
	m *posMap
}

var _ gone.Sink = goneSink{}

func (s goneSink) Errorf(pos syntax.Pos, format string, args ...any) {
	base.ErrorfAt(s.m.makeXPos(pos), 0, format, args...)
}
