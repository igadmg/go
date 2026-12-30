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
	"strings"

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
	Version int `json:"version"`
	// Hash is the hash of the type in hex, after hashPrefix. Without the
	// prefix it is one from before D102.
	Hash string `json:"hash"`
	// Old is the hash that saves of this version made before D102 hold.
	Old string `json:"old,omitempty"`
}

// hashPrefix marks the hashes of D102 in the manifest: of the structure of
// the saved data. Those before it were of the type names in the source.
const hashPrefix = "2:"

// typeHash is the structural hash of a type; old is its hash by the rules
// before D102. A type whose old hash is the one in the manifest did not
// change: it keeps its version and gets the new hash there.
type typeHash struct {
	sum, old [16]byte
}

type schemaManifest struct {
	Types map[string]schemaEntry `json:"types"`
}

type schemaState struct {
	dir    string
	loaded map[string]schemaEntry
	next   map[string]schemaEntry
	err    error // the manifest is there but cannot be read: write keeps it
}

func newSchemaState(dir string, file *syntax.File) *schemaState {
	s := &schemaState{
		loaded: map[string]schemaEntry{},
		next:   map[string]schemaEntry{},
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
// field type, which is hashed (D86). FlagRead says what the code does (D114).
// ecs.FieldFlags applies the same mask to
// the runtime fingerprint.
const schemaCodegenFlags uint32 = flagA | flagRef | flagRead

// A transient or a computed (D131) field is never saved, so it is not part of
// the save schema: adding, changing or removing one changes no type version.
// ecs.TypeDesc.Fingerprint leaves them out the same way.
func schemaFields(fields []descField) []descField {
	out := fields[:0:0]
	for _, f := range fields {
		if f.flags&(flagTransient|flagComputed) == 0 {
			out = append(out, f)
		}
	}
	return out
}

func descriptorHash(name string, kind uint8, fields []descField) typeHash {
	fields = schemaFields(fields)
	return typeHash{
		sum: hashFields(name, kind, fields, descField.saved),
		old: hashFields(name, kind, fields, func(f descField) string {
			if kind == kindQuery {
				// A query had only pointers then: a field that is a copy now
				// (D130) was one.
				return "*" + strings.TrimPrefix(f.typ, "*")
			}
			return f.typ
		}),
	}
}

func hashFields(name string, kind uint8, fields []descField, typ func(descField) string) [16]byte {
	h := md5.New()
	writeSchemaString(h, name)
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(kind))
	h.Write(b[:])
	binary.LittleEndian.PutUint64(b[:], uint64(len(fields)))
	h.Write(b[:])
	for _, f := range fields {
		writeSchemaString(h, f.name)
		writeSchemaString(h, typ(f))
		binary.LittleEndian.PutUint32(b[:4], f.flags&^(schemaCodegenFlags|f.inherited))
		h.Write(b[:4])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

func combineHash(base typeHash, refs map[string]typeHash) typeHash {
	if len(refs) == 0 {
		return base
	}
	return typeHash{
		sum: combineSums(base.sum, refs, func(h typeHash) [16]byte { return h.sum }),
		old: combineSums(base.old, refs, func(h typeHash) [16]byte { return h.old }),
	}
}

func combineSums(base [16]byte, refs map[string]typeHash, sum func(typeHash) [16]byte) [16]byte {
	h := md5.New()
	h.Write(base[:])
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		writeSchemaString(h, name)
		ref := sum(refs[name])
		h.Write(ref[:])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

// add assigns a schema version, bumping it only when the structural hash
// (including referenced component hashes) changed since the manifest.
func (s *schemaState) add(name string, kind uint8, fields []descField, refs map[string]typeHash) (schemaEntry, typeHash) {
	own := descriptorHash(name, kind, fields)
	h := combineHash(own, refs)

	e := schemaEntry{Version: 1, Hash: hashPrefix + hex.EncodeToString(h.sum[:])}
	if prev, ok := s.loaded[name]; ok {
		switch prev.Hash {
		case e.Hash:
			e = prev
		case hex.EncodeToString(h.old[:]):
			e.Version = prev.Version
			// What ecs.TypeDesc.Fingerprint gave: the fields alone.
			e.Old = hex.EncodeToString(own.old[:])
		default:
			e.Version = prev.Version + 1
		}
	}
	s.next[name] = e
	return e, h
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
