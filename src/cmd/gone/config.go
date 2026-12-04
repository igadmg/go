// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// configFile is the name of the generator configuration in the main module.
const configFile = "gone.ext"

// Config lists the external generators of a module.
//
// A generator is an ordinary program; it is built with this toolchain and run
// once per `gone generate`. The name is used in diagnostics and must be
// unique. The tool is an import path or a directory relative to the module
// root.
type Config struct {
	Generators []GeneratorConfig `json:"generators"`
}

// GeneratorConfig is one entry of gone.ext.
type GeneratorConfig struct {
	Name string `json:"name"`
	Tool string `json:"tool"`
}

// loadConfig reads gone.ext from root. A missing file is an empty config: a
// module without external generators still builds with the compiler's own
// generators.
func loadConfig(root string) (*Config, error) {
	name := filepath.Join(root, configFile)
	data, err := os.ReadFile(name)
	if os.IsNotExist(err) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %v", name, err)
	}

	var cfg Config
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}

	seen := make(map[string]bool, len(cfg.Generators))
	for i := range cfg.Generators {
		g := &cfg.Generators[i]
		g.Name = strings.TrimSpace(g.Name)
		g.Tool = strings.TrimSpace(g.Tool)
		if g.Name == "" {
			return nil, fmt.Errorf("%s: generator %d has no name", name, i)
		}
		if g.Tool == "" {
			return nil, fmt.Errorf("%s: generator %q has no tool", name, g.Name)
		}
		if seen[g.Name] {
			return nil, fmt.Errorf("%s: duplicate generator %q", name, g.Name)
		}
		seen[g.Name] = true
	}
	return &cfg, nil
}

// toolPath returns the argument for `go build` that builds g.
func (g GeneratorConfig) toolPath(root string) string {
	if filepath.IsAbs(g.Tool) {
		return g.Tool
	}
	if strings.HasPrefix(g.Tool, "./") || strings.HasPrefix(g.Tool, "../") {
		return filepath.Join(root, g.Tool)
	}
	return g.Tool
}

// toolName is the binary base name of the generator. On Windows it carries
// the .exe suffix: go build -o writes exactly the name it is given, and
// os/exec does not find an executable without an extension there.
func (g GeneratorConfig) toolName() string {
	name := g.Name
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return name + exeSuffix()
}

// exeSuffix is the executable file suffix of the host.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
