// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command gog-gen generates entity lifecycle code.
package main

import (
	"gone.ext/gog/gen"
	"gone.ext/sdk"
)

func main() { sdk.Main(gen.New()) }
