// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package objabi

// The state files of a GONE ECS package: the compiler's generator keeps
// them next to the package sources, and they are committed (D28). The
// compiler reads the schema manifest to number type versions and rewrites
// both after generation; cmd/go hashes them into the compile action (D42);
// the gone driver materializes them with the package and reads the meta
// files of a module for its queries. One definition for all of them (H8).
const (
	GoneSchemaFile = "0.gone_schema.json"
	GoneMetaFile   = "0.gone_meta.json"
)

// GoneStateFiles returns the state files in a fixed order.
func GoneStateFiles() []string {
	return []string{GoneSchemaFile, GoneMetaFile}
}
