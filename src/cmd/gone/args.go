// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "strings"

// buildFlagsWithValue are the go build/test flags that consume the next
// argument. Flag names are stored without the leading dash.
var buildFlagsWithValue = map[string]bool{
	"-asmflags": true, "-buildmode": true, "-buildvcs": true, "-compiler": true,
	"-compat": true, "-count": true, "-covermode": true, "-coverpkg": true,
	"-coverprofile": true, "-cpu": true, "-cpuprofile": true, "-exec": true,
	"-fuzz": true, "-fuzzminimizetime": true, "-fuzztime": true, "-gcflags": true,
	"-gccgoflags": true, "-installsuffix": true, "-ldflags": true, "-list": true,
	"-memprofile": true, "-memprofilerate": true, "-mod": true, "-modfile": true,
	"-mutexprofile": true, "-o": true, "-overlay": true, "-p": true, "-pgo": true,
	"-pkgdir": true, "-run": true, "-shuffle": true, "-skip": true,
	"-tags": true, "-timeout": true, "-toolexec": true, "-trace": true,
	"-vet": true, "-bench": true, "-benchtime": true, "-blockprofile": true,
	"-blockprofilerate": true, "-outputdir": true,
}

// packageArgs extracts the package patterns from go build/test arguments.
// It is a best-effort parser: known value flags are skipped, all other flags
// are booleans, and -args ends the package list.
func packageArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-args" || arg == "--" {
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			name, _, hasValue := strings.Cut(arg, "=")
			if !hasValue && buildFlagsWithValue[name] && i+1 < len(args) {
				i++
			}
			continue
		}
		out = append(out, arg)
	}
	return out
}

// runTarget returns the first package/file argument of go run. Everything
// after it belongs to the program, not to the build.
func runTarget(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			name, _, hasValue := strings.Cut(arg, "=")
			if !hasValue && buildFlagsWithValue[name] && i+1 < len(args) {
				i++
			}
			continue
		}
		return arg
	}
	return ""
}
