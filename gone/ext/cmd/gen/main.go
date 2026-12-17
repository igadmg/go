// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command gen runs the gog and net generators of gone.ext on one load of
// the packages (D96). In gone.ext:
//
//	{"name": "gen", "tool": "gone.ext/cmd/gen", "generators": ["gog", "net"]}
package main

import (
	gog "gone.ext/gog/gen"
	net "gone.ext/net/gen"
	"gone.ext/sdk"
)

func main() { sdk.Main(gog.New(), net.New()) }
