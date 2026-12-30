// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// keepEOLEnv tells gofmt to leave the line ends of Go files as they are
// (cmd/gofmt/gone.go).
const keepEOLEnv = "GONE_FMT_KEEP_EOL"

// fmt is the "gone fmt" command (D149): go fmt, which formats the .gone files of
// the packages with their Go files. It needs nothing generated. Files are
// formatted as well, with packages or alone; go fmt takes no .gone file by name.
func (d *driver) fmt(args []string) error {
	flags, packages, files := d.fmtArgs(args)
	if len(files) == 0 {
		return d.runFmt(d.command(append([]string{"fmt"}, args...)...))
	}
	var err error
	print, run := false, true
	for a := range scanArgs(flags, buildArgs) {
		switch on := !a.hasValue || a.value != "false"; a.name {
		case "-n":
			print, run = on || print, !on
		case "-x":
			print = print || on
		case "-mod", "-modfile", "-modcacherw", "-overlay": // of the packages
		default:
			return fmt.Errorf("fmt: go fmt has no flag %s", a.name)
		}
	}
	if len(packages) > 0 {
		err = d.runFmt(d.command(slices.Concat([]string{"fmt"}, flags, packages)...))
	}
	gofmt := append([]string{filepath.Join(d.goenv("GOROOT"), "bin", "gofmt"+d.goenv("GOEXE")), "-l", "-w"}, files...)
	if print {
		fmt.Println(strings.Join(gofmt, " "))
	}
	if run {
		cmd := d.command()
		cmd.Path, cmd.Args, cmd.Err = gofmt[0], gofmt, nil
		if filesErr := d.runFmt(cmd); err == nil {
			err = filesErr
		}
	}
	return err
}

// fmtArgs splits the arguments of gone fmt. If one of them is a .gone file, files
// are all that are files, those of Go too. Otherwise go fmt takes them all.
func (d *driver) fmtArgs(args []string) (flags, packages, files []string) {
	gone, from := false, 0
	for a := range scanArgs(args, buildArgs) {
		ext := filepath.Ext(a.value)
		switch {
		case a.name != "":
			flags = append(flags, args[from:a.end]...)
		case (ext == ".go" || ext == ".gone") && !d.isDir(a.value):
			files = append(files, a.value)
			gone = gone || ext == ".gone"
		default:
			packages = append(packages, a.value)
		}
		from = a.end
	}
	if !gone {
		return nil, nil, nil
	}
	return flags, packages, files
}

func (d *driver) isDir(name string) bool {
	if !filepath.IsAbs(name) {
		name = filepath.Join(d.cwd, name)
	}
	fi, err := os.Stat(name)
	return err == nil && fi.IsDir()
}

func (d *driver) runFmt(cmd *exec.Cmd) error {
	cmd.Env = append(cmd.Env, keepEOLEnv+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
