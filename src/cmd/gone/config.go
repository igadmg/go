// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"cmd/internal/objabi"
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
// once per round of packages (generationRound). The name is used in
// diagnostics and must be unique. The tool is an import path or a directory
// relative to the module root.
type Config struct {
	Generators []GeneratorConfig `json:"generators"`

	// Output says where the files of the generators go (D98): "tree" (or
	// empty), into the package directories; "cache", into the driver
	// cache, from where an overlay adds them to their packages for the go
	// commands of the driver, for the generators and for the editor.
	Output string `json:"output,omitempty"`
}

// Values of Config.Output.
const (
	outputTree  = "tree"
	outputCache = "cache"
)

// cacheOutput reports whether the generator output goes to the cache.
func (c *Config) cacheOutput() bool { return c != nil && c.Output == outputCache }

// GeneratorConfig is one entry of gone.ext.
type GeneratorConfig struct {
	Name string `json:"name"`
	Tool string `json:"tool"`

	// Generators are the names of the generators the tool runs, when it
	// runs more than one on one load of the packages (sdk.Main with
	// several, D96); each file of its output names its generator. Empty:
	// the tool is the generator Name.
	Generators []string `json:"generators,omitempty"`
}

// produces returns the names of the generators the tool runs.
func (g GeneratorConfig) produces() []string {
	if len(g.Generators) > 0 {
		return g.Generators
	}
	return []string{g.Name}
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

	switch cfg.Output = strings.TrimSpace(cfg.Output); cfg.Output {
	case "", outputTree, outputCache:
	default:
		return nil, fmt.Errorf("%s: output %q: want %q or %q", name, cfg.Output, outputTree, outputCache)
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
		for j, gen := range g.Generators {
			gen = strings.TrimSpace(gen)
			g.Generators[j] = gen
			if gen == "" {
				return nil, fmt.Errorf("%s: generator %q lists an empty name", name, g.Name)
			}
			if gen != g.Name && seen[gen] {
				return nil, fmt.Errorf("%s: duplicate generator %q", name, gen)
			}
			seen[gen] = true
		}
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

// buildArg returns the `go build` argument that builds g when the go command
// runs in runDir. The go command rejects an absolute directory that does not
// lexically match the module root: t.TempDir() on darwin returns /var/...
// while getcwd() says /private/var/..., so `go build /var/.../gen` fails with
// "directory ... outside main module". A tool path inside the module is
// therefore addressed relative to runDir, which go accepts as "./x" or
// "../x"; an import path is passed through untouched.
func (g GeneratorConfig) buildArg(root, runDir string) string {
	tool := g.toolPath(root)
	if !filepath.IsAbs(tool) {
		return tool
	}
	rel, err := filepath.Rel(runDir, tool)
	if err != nil {
		return tool
	}
	switch {
	case rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)):
		return rel
	case rel == ".":
		return "."
	default:
		return "." + string(filepath.Separator) + rel
	}
}

// toolName is the binary base name of the generator, its own for every name
// (R56): the generators of one gone.ext may be x/gen and y/gen. On Windows
// it carries the .exe suffix: go build -o writes exactly the name it is
// given, and os/exec does not find an executable without an extension there.
func (g GeneratorConfig) toolName() string {
	return objabi.GonePathName(g.Name) + exeSuffix()
}

// exeSuffix is the executable file suffix of the host.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
