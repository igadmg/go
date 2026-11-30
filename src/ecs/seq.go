// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "iter"

// Seq is the iterator type used by generated world queries.
type Seq[T any] = iter.Seq[T]
