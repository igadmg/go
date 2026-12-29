// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"slices"

	"goex/gobex"
	"internal/ecsschema"
)

// SchemaFormat is the version of the schema header itself.
const SchemaFormat = 1

// TypeSchema is the persisted fingerprint of one type. Hash covers the type
// structure (name, kind, ordered fields), not the runtime Type ID.
type TypeSchema struct {
	Name    string
	Kind    TypeKind
	Version int
	Hash    [16]byte

	old [16]byte // TypeDesc.OldHash: saves of this version may hold it too
}

// same reports whether the type of a save has the structure of s.
func (s TypeSchema) same(saved TypeSchema) bool {
	return saved.Hash == s.Hash || s.old != [16]byte{} && saved.Hash == s.old
}

// Schema is the structural fingerprint of all registered ECS types.
//
// Hash is an MD5 over sorted type names and their fingerprints. Runtime Type
// IDs are deliberately excluded: they depend on package init order.
type Schema struct {
	Format int
	Hash   [16]byte
	Types  map[string]TypeSchema
}

// codegenFlags are the field flags that only add code to the generated
// package and say nothing about the stored data: ecs:"a" generates accessors
// (D38). They are left out of the fingerprint, so tagging a field neither
// bumps the type version nor invalidates a save. FlagRef follows from the
// field type, which is hashed (D86). FlagRead says what the code does
// (D114). The generator applies the same mask (gen/ecs schema.go,
// schemaCodegenFlags).
const codegenFlags = FlagA | FlagRef | FlagRead

// writeString hashes a length-prefixed string: a hash of name and type must
// not depend on where one ends and the other begins.
func writeString(h hash.Hash, s string) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(len(s)))
	h.Write(b[:])
	h.Write([]byte(s))
}

// Fingerprint returns an MD5 of the type structure. Version is excluded so
// that it can be bumped independently when the structure changes; codegen-only
// flags are excluded as well (codegenFlags), and so are transient and computed
// fields, which are never saved.
func (d *TypeDesc) Fingerprint() [16]byte {
	if h := parseHash(d.Hash); h != [16]byte{} {
		return h
	}
	fields := make([]ecsschema.Field, 0, len(d.Fields))
	for _, f := range d.Fields {
		if f.Flags&(FlagTransient|FlagComputed) != 0 {
			// Never saved: not part of the save schema (gen/ecs
			// schemaFields).
			continue
		}
		fields = append(fields, ecsschema.Field{Name: f.Name, Type: f.Type, Flags: uint32(f.Flags &^ codegenFlags)})
	}
	return ecsschema.Hash(d.Name, uint8(d.Kind), fields)
}

// parseHash reads a hash of a TypeDesc; zero if there is none.
func parseHash(s string) (h [16]byte) {
	if len(s) == hex.EncodedLen(len(h)) {
		if _, err := hex.Decode(h[:], []byte(s)); err != nil {
			return [16]byte{}
		}
	}
	return h
}

// persisted reports whether values of this kind are written to save files.
// Only those take part in the save schema: queries, systems and events never
// reach a save, so changing them must not invalidate existing saves.
func (k TypeKind) persisted() bool {
	return k == KindArchetype || k == KindComponent
}

func schemaOf(pkgs []PackageI) Schema {
	s := Schema{Format: SchemaFormat, Types: map[string]TypeSchema{}}
	for _, p := range pkgs {
		if p == nil {
			continue
		}
		for _, d := range p.TypeDescs() {
			if d == nil || d.Name == "" || !d.Kind.persisted() {
				continue
			}
			s.Types[d.Name] = TypeSchema{
				Name:    d.Name,
				Kind:    d.Kind,
				Version: d.Version,
				Hash:    d.Fingerprint(),
				old:     parseHash(d.OldHash),
			}
		}
	}

	names := make([]string, 0, len(s.Types))
	for name := range s.Types {
		names = append(names, name)
	}
	slices.Sort(names)

	h := md5.New()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(len(names)))
	h.Write(b[:])
	for _, name := range names {
		ts := s.Types[name]
		writeString(h, ts.Name)
		binary.LittleEndian.PutUint64(b[:], uint64(ts.Kind))
		h.Write(b[:])
		h.Write(ts.Hash[:])
	}
	copy(s.Hash[:], h.Sum(nil))
	return s
}

// CurrentSchema builds the schema of all registered packages.
func CurrentSchema() Schema {
	pkgs := make([]PackageI, 0, len(EcsPackagesByName))
	for _, p := range EcsPackagesByName {
		pkgs = append(pkgs, p)
	}
	return schemaOf(pkgs)
}

// Changed returns names of types whose structure differs from prev, including
// newly added ones.
func (s Schema) Changed(prev Schema) []string {
	var names []string
	for name, cur := range s.Types {
		old, ok := prev.Types[name]
		if !ok || !cur.same(old) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// Reconcile adopts saved versions and increments them for types whose
// structure changed. Unchanged types keep the version from the save file, so a
// later save does not lose version history. New types keep their generated
// version.
func (s *Schema) Reconcile(prev Schema) []string {
	var changed []string
	for name, ts := range s.Types {
		if old, ok := prev.Types[name]; ok {
			if !ts.same(old) {
				ts.Version = old.Version + 1
				changed = append(changed, name)
			} else {
				ts.Version = old.Version
			}
		} else {
			changed = append(changed, name)
		}
		s.Types[name] = ts
		setTypeVersion(name, ts.Version)
	}
	slices.Sort(changed)
	return changed
}

func setTypeVersion(name string, version int) {
	for _, p := range EcsPackagesByName {
		for _, d := range p.TypeDescs() {
			if d != nil && d.Name == name {
				d.Version = version
			}
		}
	}
}

// MigrationNeeded reports that the save is older and needs forward migrators.
type MigrationNeeded struct {
	Types []string
}

func (e *MigrationNeeded) Error() string {
	return fmt.Sprintf("ecs: save needs migration: %v", e.Types)
}

// Check verifies the save direction.
//
// A newer save must never be loaded into an older binary. An older component
// is allowed only if the caller provides a forward migrator for it. An older
// entity needs none (D111): its section lists the components it holds, and
// each of them is checked by itself: an added one loads as zero, a removed
// one goes through SkipMigrated. Version-only mismatches and
// same-version/hash mismatches are errors.
func (s Schema) Check(saved Schema) error {
	if saved.Format != s.Format {
		return fmt.Errorf("ecs: unsupported save schema format %d (current %d)", saved.Format, s.Format)
	}

	var migrate []string
	for name, cur := range s.Types {
		old, ok := saved.Types[name]
		if !ok {
			// New type: there is no old data to migrate.
			continue
		}
		switch {
		case old.Version > cur.Version:
			return fmt.Errorf("ecs: save is newer than this build for %s: %d > %d", name, old.Version, cur.Version)
		case old.Version < cur.Version:
			if cur.Kind != KindArchetype && !HasMigration(name) {
				migrate = append(migrate, name)
			}
		case !cur.same(old):
			return fmt.Errorf("ecs: same version but different structure for %s", name)
		}
	}
	if len(migrate) > 0 {
		slices.Sort(migrate)
		return &MigrationNeeded{Types: migrate}
	}
	return nil
}

// SchemaHeader is the save-file header. It stores the global hash and the
// per-type fingerprints/versions needed for migration.
type SchemaHeader struct {
	Format int
	Hash   [16]byte
	Types  []TypeSchema
}

// Header returns a deterministic, sorted save header.
func (s Schema) Header() SchemaHeader {
	names := make([]string, 0, len(s.Types))
	for name := range s.Types {
		names = append(names, name)
	}
	slices.Sort(names)
	h := SchemaHeader{Format: s.Format, Hash: s.Hash, Types: make([]TypeSchema, 0, len(names))}
	for _, name := range names {
		h.Types = append(h.Types, s.Types[name])
	}
	return h
}

// Save writes the schema header through gobex.
func (s Schema) Save(w *gobex.Encoder) error {
	return w.Encode(s.Header())
}

// LoadSchema reads a schema header through gobex.
func LoadSchema(r *gobex.Decoder) (Schema, error) {
	var h SchemaHeader
	if err := r.Decode(&h); err != nil {
		return Schema{}, err
	}
	s := Schema{Format: h.Format, Hash: h.Hash, Types: make(map[string]TypeSchema, len(h.Types))}
	for _, ts := range h.Types {
		s.Types[ts.Name] = ts
	}
	return s, nil
}
