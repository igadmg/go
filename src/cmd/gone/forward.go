// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
)

// forwarded returns the arguments of the go command that runs gone verb args,
// or nil if the driver has something to do for it (D151). The go command of
// this toolchain reads .gone files by itself; these commands compile nothing of
// the main module, so there is nothing to generate for them. The exceptions are
// go list -export and go tool with a tool of the main module: they build with
// what the last command of the driver left in the tree, without the query files.
//
// A verb that neither knows stays an error of the driver.
func forwarded(verb string, args []string) []string {
	switch verb {
	case "bug", "doc", "env", "get", "mod", "telemetry", "tool", "version", "work":
	case "list", "clean":
		// Without arguments these are the driver's own.
		if len(args) == 0 {
			return nil
		}
	case "help":
		if len(args) == 0 {
			return nil
		}
		switch args[0] {
		case "generate", "overlay":
			return nil // go generate is another command
		}
	default:
		return nil
	}
	return append([]string{verb}, args...)
}

// runForwarded runs the go command and returns its exit code. It does without
// a driver: the commands work outside a module and with a broken gone.ext.
func runForwarded(args []string) int {
	name, err := goCommand()
	if err != nil {
		log.Fatal(err)
	}
	cmd := exec.Command(name, args...)
	cmd.Env = baseEnv()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		// The go command has said what is wrong.
		if code := exit.ExitCode(); code > 0 {
			return code
		}
		return 1
	}
	if err != nil {
		log.Fatal(err)
	}
	return 0
}
