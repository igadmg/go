// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command gone is the build driver for external GONE generators.
//
// GONE compiles .gone files itself, but annotation-driven generators such as
// gog and net are ordinary programs, not part of the compiler. This command
// gives them a stable input: it materializes every .gone package after the
// in-compiler generators have run (plain Go plus materialize.json), builds an
// overlay from which the generators read it in place of the .gone sources,
// runs the configured generators, and writes their files before go build/test.
//
// The compiler does not know any generator. The driver does not know any
// generator's domain: it only knows the gone.ext config, the JSON protocol,
// and where the generated files go.
//
// Usage:
//
//	gone generate [-C dir] [build flags] [packages]
//	gone build [go build arguments]
//	gone test [go test arguments]
//	gone run [go run arguments]
//	gone install [go install arguments]
//	gone vet [go vet arguments]
//	gone fix [go fix arguments]
//	gone fmt [packages and files]
//	gone clean
//	gone list
//	gone overlay [packages]
//	gone doc|env|get|mod|tool|version|work|... [arguments of the go command]
//
// The last ones need nothing generated and are the go command's own, as are
// gone list and gone clean with arguments (forward.go).
//
// A package with .gone files is materialized with the compiler flag
// -gone-materialize; the artifact is cached under $GOCACHE/gone (or
// $GONE_CACHE). Generators are built from gone.ext, a JSON file in the main
// module root:
//
//	{
//	  "output": "tree",
//	  "generators": [
//	    {"name": "gen", "tool": "gone.ext/cmd/gen", "generators": ["gog", "net"]}
//	  ]
//	}
//
// The fields are described at Config. The driver, the protocol and the
// generators are documented in gone/doc/14.external-generators.md.
package main

import (
	"fmt"
	"log"
	"os"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("gone: ")

	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	// -C dir must be the first flag, as for the go command. Enter dir before
	// newDriver computes the working directory, the module root and the
	// cache, and drop the flag: the go commands then run in dir already.
	dir, args := chdirFlag(os.Args[2:])
	if dir != "" {
		if err := os.Chdir(dir); err != nil {
			log.Fatal(err)
		}
	}

	if goArgs := forwarded(os.Args[1], args); goArgs != nil {
		os.Exit(runForwarded(goArgs))
	}

	d, err := newDriver()
	if err != nil {
		log.Fatal(err)
	}

	switch os.Args[1] {
	case "generate":
		err = d.generateCmd(args)
	case "build":
		err = d.build(args)
	case "install":
		err = d.install(args)
	case "test":
		err = d.test(args)
	case "run":
		err = d.run(args)
	case "vet":
		err = d.vet(args)
	case "fix":
		err = d.fix(args)
	case "fmt":
		err = d.fmt(args)
	case "clean":
		err = d.clean()
	case "list":
		err = d.list()
	case "overlay":
		err = d.overlay(args)
	case "help", "-h", "-help", "--help":
		usage()
		return
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage:
  gone generate [flags] [packages]
                             materialize .gone packages and run external generators
                             (build flags such as -tags, -mod, -modfile apply)
  gone build  [arguments]    generate the named packages and run go build
  gone test   [arguments]    generate the named packages and run go test
  gone run    [arguments]    generate the named package and run go run
  gone install [arguments]   generate the named packages and run go install
  gone vet    [arguments]    generate the named packages and run go vet
  gone fix    [arguments]    generate the named packages and run go fix, which
                             leaves the packages with .gone files alone
  gone fmt    [packages]     format the .gone and .go files of the packages, and
                             the named files, and print which ones changed
  gone clean                 remove the GONE cache, the generated files and .gone
  gone list                  show the active generators and packages
  gone overlay [packages]    write the editor overlay (GONE_OVERLAY) and exit

These are the commands of go, with its arguments and nothing generated:
  gone bug, doc, env, get, mod, telemetry, tool, version, work
  gone list, clean           with arguments, as in gone list -m all
  gone help <topic>          see gone help help

As with the go command, -C dir must be the first flag after the command.

The driver reads gone.ext from the main module root:
  {"generators": [{"name": "gen", "tool": "gone.ext/cmd/gen", "generators": ["gog", "net"]}]}
"generators" of an entry lists the generators of a tool that has several.
A top-level "output": "cache" keeps the generated files in the cache instead
of the package directories ("tree", the default).

Environment:
  GONE_CACHE   the cache (default: $GOCACHE/gone, or gone in the user cache directory)
  GONE_GO      the go command (default: the one next to gone, then of its GOROOT, then in PATH)
  GONE_ROOT    the module root (default: the directory of go env GOMOD)
`)
}
