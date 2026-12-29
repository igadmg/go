// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"iter"
	"strings"
)

// buildFlagsWithValue are the go build/test/run flags that take a value and
// so consume the next argument when written without "=". Names are stored
// with a single leading dash; scanArgs normalizes "--x" and "-test.x" to
// "-x" before the lookup.
//
// Keep in sync with the go command:
//   - cmd/go/internal/work/build.go: AddBuildFlags (including the debug
//     flags), AddCoverFlags, and go build -o;
//   - cmd/go/internal/base/flag.go: AddChdirFlag (-C), AddModFlag,
//     AddModCommonFlags;
//   - cmd/go/internal/run/run.go: -exec;
//   - cmd/go/internal/test/testflag.go: the test flags (also accepted with
//     the "test." prefix);
//   - cmd/go/internal/vet: -vettool, and the flags of go tool vet -flags. Its
//     -c takes a value, but that of go test does not: -c=N works for both.
//
// Every other flag is a boolean (-a, -n, -x, -v, -race, -msan, -asan,
// -buildvcs, -cover, -json, -c, -short, ...): -buildvcs=false works through
// "=", and "-buildvcs pkg" must not take pkg as its value. A flag the go
// command does not know is also taken as a boolean.
var buildFlagsWithValue = map[string]bool{
	// build flags
	"-C": true, "-asmflags": true, "-buildmode": true, "-compiler": true,
	"-gcflags": true, "-gccgoflags": true, "-installsuffix": true,
	"-ldflags": true, "-mod": true, "-modfile": true, "-o": true,
	"-overlay": true, "-p": true, "-pgo": true, "-pkgdir": true,
	"-tags": true, "-toolexec": true, "-covermode": true, "-coverpkg": true,
	"-debug-actiongraph": true, "-debug-runtime-trace": true, "-debug-trace": true,
	// go run, go test
	"-exec": true,
	// go vet
	"-vettool": true, "-printf.funcs": true, "-unusedresult.funcs": true,
	"-unusedresult.stringmethods": true, "-printfuncs": true,
	"-unusedfuncs": true, "-unusedstringmethods": true,
	// test flags
	"-vet": true, "-bench": true, "-benchtime": true, "-blockprofile": true,
	"-blockprofilerate": true, "-count": true, "-coverprofile": true,
	"-cpu": true, "-cpuprofile": true, "-fuzz": true, "-fuzzminimizetime": true,
	"-fuzztime": true, "-list": true, "-memprofile": true,
	"-memprofilerate": true, "-mutexprofile": true,
	"-mutexprofilefraction": true, "-outputdir": true, "-parallel": true,
	"-run": true, "-shuffle": true, "-skip": true, "-timeout": true,
	"-trace": true,
}

// goArg is one argument of a go build/test/run command line.
type goArg struct {
	// name is the normalized flag name ("-tags" for -tags, --tags and
	// -test.tags); "" for a positional argument (a package or a file).
	name string
	// value is the flag value: after "=", or the next argument of a value
	// flag. For a positional argument, it is the argument itself.
	value string
	// hasValue reports whether the flag had a value.
	hasValue bool
	// end is the index in args just past the argument (and its value).
	end int
}

// argMode says how a bare "--" is read, which differs between go commands.
type argMode int

const (
	// buildArgs is go build, go run and gone generate: the flag package
	// ends the flags at "--", and the arguments after it are packages or
	// files (for go run, the target and then the program's arguments). A
	// "--" after a package is itself a positional argument: the flags ended
	// at the package already.
	buildArgs argMode = iota
	// testArgs is go test: "--" and everything after it go to the test
	// binary (cmd/go/internal/test/testflag.go).
	testArgs
)

// scanArgs walks go build/test/run arguments the way the go command reads
// them, as far as the driver needs: known value flags take the next argument,
// all other flags are booleans, -args ends the arguments of the go command,
// and "--" is read as mode says. It is best-effort: it never fails.
func scanArgs(args []string, mode argMode) iter.Seq[goArg] {
	return func(yield func(goArg) bool) {
		positional := false
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if arg == "--" {
				if mode == testArgs {
					return
				}
				if !positional {
					// The rest are packages or files, even those that
					// look like flags.
					for j := i + 1; j < len(args); j++ {
						if !yield(goArg{value: args[j], hasValue: true, end: j + 1}) {
							return
						}
					}
					return
				}
				// After a package, "--" is one more positional argument.
				if !yield(goArg{value: arg, hasValue: true, end: i + 1}) {
					return
				}
				continue
			}
			if !strings.HasPrefix(arg, "-") || arg == "-" {
				positional = true
				if !yield(goArg{value: arg, hasValue: true, end: i + 1}) {
					return
				}
				continue
			}
			name, value, hasValue := strings.Cut(arg, "=")
			name = normalizeFlag(name)
			if name == "-args" {
				return
			}
			if !hasValue && buildFlagsWithValue[name] && i+1 < len(args) {
				i++
				value, hasValue = args[i], true
			}
			if !yield(goArg{name: name, value: value, hasValue: hasValue, end: i + 1}) {
				return
			}
		}
	}
}

// normalizeFlag maps --x to -x and -test.x to -x.
func normalizeFlag(name string) string {
	if strings.HasPrefix(name, "--") {
		name = name[1:]
	}
	if rest, ok := strings.CutPrefix(name, "-test."); ok {
		name = "-" + rest
	}
	return name
}

// packageArgs extracts the package patterns (or .go files) from go
// build/test arguments.
func packageArgs(args []string, mode argMode) []string {
	var out []string
	for a := range scanArgs(args, mode) {
		if a.name == "" {
			out = append(out, a.value)
		}
	}
	return out
}

// runTarget returns the target of go run and the arguments of the go command
// (up to and including the target). Like the go command
// (cmd/go/internal/run), the target is every leading .go file argument, or
// else the first package argument. Everything after the target belongs to
// the program, not to the build.
func runTarget(args []string) (targets []string, goArgs []string) {
	end := 0
	for a := range scanArgs(args, buildArgs) {
		if a.name != "" {
			if len(targets) > 0 {
				break // a flag of the program
			}
			continue
		}
		if !strings.HasSuffix(a.value, ".go") {
			if len(targets) == 0 {
				return []string{a.value}, args[:a.end]
			}
			break
		}
		targets = append(targets, a.value)
		end = a.end
	}
	if len(targets) == 0 {
		return nil, args
	}
	return targets, args[:end]
}

// extractTags returns the value of the last -tags (or --tags) flag in args.
// Only the generation side uses it; the final go command receives the
// original args. The flags end at "--" in every go command, so the mode
// does not matter here.
func extractTags(args []string) string {
	tags := ""
	for a := range scanArgs(args, buildArgs) {
		if a.name == "-tags" {
			tags = a.value
		}
	}
	return tags
}

// forwardedFlags returns the module flags of args (-mod, -modfile) as
// -name=value, for the go commands the driver runs itself (go list,
// materialization, generators): they must see the same module graph as the
// final go build. -tags is kept apart (driver.tags) since the materialize
// cache key includes it.
//
// -overlay is not forwarded: the driver passes its own overlays to the
// materialize retry and to the generators, and a command-line -overlay
// replaces the one from GOFLAGS rather than merging with it.
func forwardedFlags(args []string) []string {
	var out []string
	for a := range scanArgs(args, buildArgs) {
		switch a.name {
		case "-mod", "-modfile":
			if a.hasValue {
				out = append(out, a.name+"="+a.value)
			}
		}
	}
	return out
}

// hasFlag reports whether args have the flag name ("-overlay").
func hasFlag(args []string, name string) bool {
	for a := range scanArgs(args, buildArgs) {
		if a.name == name {
			return true
		}
	}
	return false
}

// chdirFlag removes a leading -C dir (or -C=dir, --C, --C=dir) from args.
// Like the go command, the driver accepts -C only as the first flag: the
// directory must be entered before anything else (the module root, the
// cache) is computed.
func chdirFlag(args []string) (dir string, rest []string) {
	if len(args) == 0 {
		return "", args
	}
	switch a := args[0]; {
	case a == "-C", a == "--C":
		if len(args) < 2 {
			return "", args
		}
		return args[1], args[2:]
	case strings.HasPrefix(a, "-C="), strings.HasPrefix(a, "--C="):
		_, dir, _ := strings.Cut(a, "=")
		return dir, args[1:]
	}
	return "", args
}
