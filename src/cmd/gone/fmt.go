// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// keepEOLEnv tells gofmt to leave the line ends of Go files as they are
// (cmd/gofmt/gone.go).
const keepEOLEnv = "GONE_FMT_KEEP_EOL"

// fmt is the "gone fmt" command (D149): go fmt, which formats the .gone files of
// the packages with their Go files. It needs nothing generated. Files are
// formatted as well; go fmt takes no .gone file by name.
func (d *driver) fmt(args []string) error {
	files := false
	for _, a := range args {
		files = files || strings.HasSuffix(a, ".gone")
	}
	cmd := d.command(append([]string{"fmt"}, args...)...)
	if files {
		gofmt := filepath.Join(d.goenv("GOROOT"), "bin", "gofmt"+d.goenv("GOEXE"))
		cmd.Path, cmd.Err = gofmt, nil
		cmd.Args = append([]string{gofmt, "-l", "-w"}, args...)
	}
	cmd.Env = append(cmd.Env, keepEOLEnv+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
