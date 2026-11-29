// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ecsschema contains the canonical hash shared by the ECS runtime
// and the GONE compiler generators.
package ecsschema

import (
	"crypto/md5"
	"encoding/binary"
	"hash"
)

// Field is one field of a type descriptor.
type Field struct {
	Name  string
	Type  string
	Flags uint32
}

func writeString(h hash.Hash, s string) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(len(s)))
	h.Write(b[:])
	h.Write([]byte(s))
}

// Hash returns an MD5 of a type structure. Version and runtime ids are not
// part of the hash.
func Hash(name string, kind uint8, fields []Field) [16]byte {
	h := md5.New()
	writeString(h, name)
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(kind))
	h.Write(b[:])
	binary.LittleEndian.PutUint64(b[:], uint64(len(fields)))
	h.Write(b[:])
	for _, f := range fields {
		writeString(h, f.Name)
		writeString(h, f.Type)
		binary.LittleEndian.PutUint32(b[:4], f.Flags)
		h.Write(b[:4])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

// Combine mixes a base hash with referenced component hashes.
func Combine(base [16]byte, refs map[string][16]byte) [16]byte {
	if len(refs) == 0 {
		return base
	}
	h := md5.New()
	h.Write(base[:])
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sortStrings(names)
	for _, name := range names {
		writeString(h, name)
		ref := refs[name]
		h.Write(ref[:])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
