// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gonemeta

import (
	"fmt"
	"slices"
	"strings"
)

// Write writes the statements that yield the row of the entity e to a query
// loop: q is the query, typ its type and ecs the name of the runtime package
// in the generated code. An absent field is not set: it is always nil, and
// may be unexported or blank.
func (r Row) Write(b *strings.Builder, indent string, q Query, typ, ecs string) {
	var conds []string
	for i, field := range r.Fields {
		if field == "" || r.Computed[i] {
			continue
		}
		// A component and a part embedded in it are of one field: vet, which go
		// test runs, reports a condition that is there twice.
		if cond := "e." + field + " == nil"; !slices.Contains(conds, cond) {
			conds = append(conds, cond)
		}
	}
	if len(conds) > 0 {
		fmt.Fprintf(b, "%sif !(%s) {\n", indent, strings.Join(conds, " || "))
	}
	fmt.Fprintf(b, "%s\tif !yield(%s{\n", indent, typ)
	fmt.Fprintf(b, "%s\t\tQuery: %s.Query{Id: e.Id},\n", indent, ecs)
	for i, f := range q.Fields {
		if f.Absent {
			continue
		}
		expr := r.Exprs[i]
		if expr == "" {
			expr = "nil"
		} else if f.Value { // never optional: expr is there
			if part, ok := strings.CutPrefix(expr, "&"); ok {
				expr = part
			} else {
				expr = "*" + expr
			}
		}
		fmt.Fprintf(b, "%s\t\t%s: %s,\n", indent, f.Name, expr)
	}
	fmt.Fprintf(b, "%s\t}) {\n%s\t\treturn\n%s\t}\n", indent, indent, indent)
	if len(conds) > 0 {
		fmt.Fprintf(b, "%s}\n", indent)
	}
}
