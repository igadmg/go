// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"log"
	"log/slog"
	"strings"
	"testing"
)

// Enum logs every ref it skips; a successful Enum logs nothing.
func TestEnumLogsSkippedRef(t *testing.T) {
	oldLogger, oldWriter, oldFlags := slog.Default(), log.Writer(), log.Flags()
	defer func() {
		slog.SetDefault(oldLogger)
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
	}()
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))

	s := newStaleStorage(t, 7105, 3)
	live := MakeRef[staleThing](s.ForgeId())
	dead := MakeRef[staleThing](s.ForgeId())
	s.Free(dead.Id)

	for range Enum([]Ref[staleThing]{live}) {
	}
	if output.Len() != 0 {
		t.Errorf("Enum of a live ref logged %q", output.String())
	}

	n := 0
	for range Enum([]Ref[staleThing]{live, dead}) {
		n++
	}
	if n != 1 {
		t.Errorf("Enum yields %d entities, want 1", n)
	}
	if got := output.String(); !strings.Contains(got, "ecs: Enum: a ref does not load and is skipped") || !strings.Contains(got, "index=1") {
		t.Errorf("Enum of a dead ref logged %q", got)
	}
}
