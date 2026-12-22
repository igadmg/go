// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

// Generator output in the cache (D98).
//
// With "output": "cache" in gone.ext the files of the external generators
// are not written to the package directories but to <cache>/out/<package>/.
// An overlay adds each to its package under the name it would have there:
// every go command of the driver gets it (runOverlay), as the final go
// build/test/run does (finalOverlay), and the editor manifest has it. The
// source tree keeps only what the user wrote.

import (
	"bytes"
	"cmd/internal/objabi"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
)

// outDir is the directory of the cache that holds the generator output.
const outDir = "out"

// outPath returns the file of the cache that holds the output name of the
// package pkg.
func (d *driver) outPath(pkg, name string) string {
	return filepath.Join(d.cache, outDir, objabi.GonePathName(pkg), name)
}

// loadOut makes the output in the cache that st records part of its
// packages: outFiles and the overlay of the go commands. A file the cache
// lost is left out; the run generates it again.
func (d *driver) loadOut(st *generatorState) {
	d.outFiles, d.outNorm = nil, nil
	for pkg, dir := range st.Cached {
		for name := range st.Files[pkg] {
			if real := d.outPath(pkg, name); fileExists(real) {
				d.addOut(filepath.Join(dir, name), real)
			}
		}
	}
	if err := d.updateRunOverlay(); err != nil {
		fmt.Fprintf(os.Stderr, "gone: %v\n", err)
	}
}

// addOut records the output real for the package path virtual.
func (d *driver) addOut(virtual, real string) {
	if d.outFiles == nil {
		d.outFiles, d.outNorm = map[string]string{}, map[string]string{}
	}
	d.outFiles[virtual] = real
	d.outNorm[normPath(virtual)] = real
}

// writeGenerated writes the file f of the package p, whose content hashes
// to sum: into the package directory, or into the cache with "output":
// "cache". A file with the same content is kept, mtime and all, so the go
// build cache stays warm. A file of the other place, from a run with the
// other setting, is removed.
func (d *driver) writeGenerated(p *listPackage, f outputFile, sum string) error {
	name := filepath.Join(p.Dir, f.Name)
	old, err := os.ReadFile(name)
	if err := checkWritable(name, old, err); err != nil {
		return err
	}
	if !d.cfg.cacheOutput() {
		if err := d.dropOut(p.ImportPath, f.Name, name); err != nil {
			return err
		}
		return d.writeChanged(name, f, sum, old, err == nil)
	}
	if err == nil {
		// Written into the tree before "output": "cache".
		if err := os.Remove(name); err != nil {
			return fmt.Errorf("removing %s: %v", name, err)
		}
		d.runListStale = true
		d.changes++
	}
	real := d.outPath(p.ImportPath, f.Name)
	if err := os.MkdirAll(filepath.Dir(real), 0o777); err != nil {
		return err
	}
	cur, err := os.ReadFile(real)
	if err := d.writeChanged(real, f, sum, cur, err == nil); err != nil {
		return err
	}
	if d.outFiles[name] == real {
		return nil
	}
	d.addOut(name, real)
	d.runListStale = true
	d.changes++
	return d.updateRunOverlay()
}

// writeChanged writes f to name unless old, its current content (if
// exists), is already sum.
func (d *driver) writeChanged(name string, f outputFile, sum string, old []byte, exists bool) error {
	if exists && hashBytes(old) == sum {
		return nil
	}
	if err := writeAtomic(name, []byte(f.Content)); err != nil {
		return fmt.Errorf("writing %s: %v", name, err)
	}
	d.runListStale = true
	d.changes++
	fmt.Fprintf(os.Stderr, "gone: %s: wrote %s\n", f.Package, f.Name)
	return nil
}

// dropOut removes the output name of the package pkg from the cache, and
// the package path virtual from the overlay.
func (d *driver) dropOut(pkg, name, virtual string) error {
	real := d.outPath(pkg, name)
	removed := false
	if err := os.Remove(real); err == nil {
		removed = true
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("removing stale %s: %v", real, err)
	}
	key := normPath(virtual)
	if _, ok := d.outNorm[key]; ok {
		for v := range d.outFiles {
			if normPath(v) == key {
				delete(d.outFiles, v)
			}
		}
		delete(d.outNorm, key)
		removed = true
	}
	if !removed {
		return nil
	}
	d.runListStale = true
	d.changes++
	return d.updateRunOverlay()
}

// buildFiles returns the files the go commands of the driver add to the
// packages: the query files of generate (D94) and the generator output in
// the cache (D98); nil when there are none.
func (d *driver) buildFiles() map[string]string {
	if len(d.genFiles) == 0 && len(d.outFiles) == 0 {
		return nil
	}
	files := make(map[string]string, len(d.genFiles)+len(d.outFiles))
	maps.Copy(files, d.outFiles)
	maps.Copy(files, d.genFiles)
	return files
}

// withBuildFiles returns replace with buildFiles added; an entry of replace
// (a blanked generated file) wins over the output in the cache it stands
// for.
func (d *driver) withBuildFiles(replace map[string]string) map[string]string {
	out := make(map[string]string, len(replace)+len(d.genFiles)+len(d.outFiles))
	have := make(map[string]bool, len(replace))
	for virtual, real := range replace {
		out[virtual] = real
		have[normPath(virtual)] = true
	}
	for virtual, real := range d.buildFiles() {
		if !have[normPath(virtual)] {
			out[virtual] = real
		}
	}
	return out
}

// updateRunOverlay makes runOverlay the overlay of genFiles and outFiles.
// Without output in the cache, it is the query overlay itself.
func (d *driver) updateRunOverlay() error {
	if len(d.outFiles) == 0 {
		d.runOverlay = d.genOverlay
		return nil
	}
	name := filepath.Join(d.cache, "run-overlay.json")
	if err := writeOverlayFile(name, d.buildFiles()); err != nil {
		d.runOverlay = d.genOverlay
		return err
	}
	d.runOverlay = name
	return nil
}

// finalOverlay adds the generator output in the cache to the overlay of the
// final go command (queryOverlay), which is also what the fast path of the
// next build takes (D95).
func (d *driver) finalOverlay() error {
	if len(d.outFiles) == 0 {
		return nil
	}
	replace := maps.Clone(d.outFiles)
	if d.queryOverlay != "" {
		data, err := os.ReadFile(d.queryOverlay)
		if err != nil {
			return err
		}
		var ov overlay
		if err := json.Unmarshal(data, &ov); err != nil {
			return fmt.Errorf("%s: %v", d.queryOverlay, err)
		}
		maps.Copy(replace, ov.Replace)
	}
	name := filepath.Join(d.cache, "final-overlay.json")
	if err := writeOverlayFile(name, replace); err != nil {
		return err
	}
	d.queryOverlay = name
	return nil
}

// writeOverlayFile writes a go command overlay of replace to name.
func writeOverlayFile(name string, replace map[string]string) error {
	data, err := json.MarshalIndent(overlay{Replace: replace}, "", "  ")
	if err != nil {
		return err
	}
	return writeIfChanged(name, append(data, '\n'))
}

// writeIfChanged writes data to name unless name has it already. A file of
// the cache that several runs share keeps its mtime then, and the fast path
// of the other runs works on (R58).
func writeIfChanged(name string, data []byte) error {
	if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := writeAtomic(name, data); err != nil {
		return fmt.Errorf("writing %s: %v", name, err)
	}
	return nil
}
