// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"slices"

	"cmd/compile/internal/syntax"
	"cmd/internal/objabi"
)

const schemaManifestName = objabi.GoneSchemaFile

const (
	kindArchetype = 1
	kindComponent = 3
	kindQuery     = 5
)

type schemaEntry struct {
	Version int    `json:"version"`
	Hash    string `json:"hash"`
}

type schemaManifest struct {
	Types map[string]schemaEntry `json:"types"`
}

type schemaState struct {
	dir      string
	loaded   map[string]schemaEntry
	next     map[string]schemaEntry
	versions map[string]int
	hashes   map[string][16]byte
	err      error // the manifest is there but cannot be read: write keeps it
}

func newSchemaState(dir string, file *syntax.File) *schemaState {
	s := &schemaState{
		loaded:   map[string]schemaEntry{},
		next:     map[string]schemaEntry{},
		versions: map[string]int{},
		hashes:   map[string][16]byte{},
	}
	if dir == "" {
		dir = metaDir(file)
	}
	if dir == "" {
		return s
	}
	s.dir = dir
	name := filepath.Join(s.dir, schemaManifestName)
	data, err := os.ReadFile(name)
	if os.IsNotExist(err) {
		return s
	}
	var m schemaManifest
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil {
		// Not an empty history: every type would start over at version 1,
		// and write would lose the versions of the saves out there (R47).
		s.err = fmt.Errorf("%s: %v", name, err)
		return s
	}
	s.loaded = m.Types
	return s
}

func writeSchemaString(h hash.Hash, s string) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(len(s)))
	h.Write(b[:])
	h.Write([]byte(s))
}

// schemaCodegenFlags are the field flags that only add code to the generated
// package and say nothing about the stored data. They are left out of the
// structural hash, so tagging a field with ecs:"a" (accessors, D38) neither
// bumps the type version nor invalidates saves. FlagRef follows from the
// field type, which is hashed (D86). ecs.FieldFlags applies the same mask to
// the runtime fingerprint.
const schemaCodegenFlags uint32 = flagA | flagRef

// A transient field is never saved, so it is not part of the save schema:
// adding, changing or removing one changes no type version. ecs.TypeDesc
// Fingerprint leaves it out the same way.
func schemaFields(fields []descField) []descField {
	out := fields[:0:0]
	for _, f := range fields {
		if f.flags&flagTransient == 0 {
			out = append(out, f)
		}
	}
	return out
}

func descriptorHash(name string, kind uint8, fields []descField) [16]byte {
	fields = schemaFields(fields)
	h := md5.New()
	writeSchemaString(h, name)
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(kind))
	h.Write(b[:])
	binary.LittleEndian.PutUint64(b[:], uint64(len(fields)))
	h.Write(b[:])
	for _, f := range fields {
		writeSchemaString(h, f.name)
		writeSchemaString(h, f.typ)
		binary.LittleEndian.PutUint32(b[:4], f.flags&^schemaCodegenFlags)
		h.Write(b[:4])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

func combineHash(base [16]byte, refs map[string][16]byte) [16]byte {
	if len(refs) == 0 {
		return base
	}
	h := md5.New()
	h.Write(base[:])
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		writeSchemaString(h, name)
		ref := refs[name]
		h.Write(ref[:])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

// add assigns a schema version, bumping it only when the structural hash
// (including referenced component hashes) changed since the manifest.
func (s *schemaState) add(name string, kind uint8, fields []descField, refs map[string][16]byte) (int, [16]byte) {
	h := combineHash(descriptorHash(name, kind, fields), refs)
	hash := hex.EncodeToString(h[:])

	version := 1
	if prev, ok := s.loaded[name]; ok {
		if prev.Hash == hash {
			version = prev.Version
		} else {
			version = prev.Version + 1
		}
	}
	s.next[name] = schemaEntry{Version: version, Hash: hash}
	s.versions[name] = version
	s.hashes[name] = h
	return version, h
}

func (s *schemaState) write() {
	if s.dir == "" || s.err != nil || len(s.next) == 0 {
		return
	}
	// Keep the entries of types this build does not see: a type behind a
	// build tag or a GOOS file, or one removed for a while, must come back
	// with its next version, not with version 1 and another hash, which old
	// saves of version 1 would be read as. The manifest is a history of
	// versions, not a list of the current types.
	types := make(map[string]schemaEntry, len(s.loaded)+len(s.next))
	for name, e := range s.loaded {
		types[name] = e
	}
	for name, e := range s.next {
		types[name] = e
	}
	data, err := json.MarshalIndent(schemaManifest{Types: types}, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	writeFileAtomic(filepath.Join(s.dir, schemaManifestName), data)
}
