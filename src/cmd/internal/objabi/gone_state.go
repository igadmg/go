// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package objabi

// The state files of a GONE ECS package: the compiler's generator keeps
// them next to the package sources, and they are committed (D28). The
// compiler reads the schema manifest to number type versions and rewrites
// both after generation; cmd/go hashes them into the compile action (D42);
// the gone driver materializes them with the package. One definition for
// the three of them (H8); gone/tools/querygen, outside cmd, spells
// GoneMetaFile itself and a test of cmd/gone checks it.
const (
	GoneSchemaFile = "0.gone_schema.json"
	GoneMetaFile   = "0.gone_meta.json"
)

// GoneStateFiles returns the state files in a fixed order.
func GoneStateFiles() []string {
	return []string{GoneSchemaFile, GoneMetaFile}
}
