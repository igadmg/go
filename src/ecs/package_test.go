// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
)

func Test_PackageEntityTypeNames(t *testing.T) {
	p := Package{
		Entities: []HasTypeIdM{
			&TypeId{Id: 1, Name: "test.Alpha"},
			&TypeId{Id: 2, Name: "test.Beta"},
		},
	}

	assert.Equal(t, []string{"test.Alpha", "test.Beta"}, p.EntityTypeNames())
}

func Test_PackageEntityTypeNamesEmpty(t *testing.T) {
	p := Package{}

	assert.Empty(t, p.EntityTypeNames())
}
