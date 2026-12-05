// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"testing"

	"goex/gobex"
)

// namedTestWorld is a SavableWorld with a storage list that can grow between
// Save and Load, as a generated world does when an entity is added (DF4).
type namedTestWorld struct {
	id     WorldT
	names  []string
	values map[string]string
}

func (w *namedTestWorld) EcsWorldId() WorldT { return w.id }
func (w *namedTestWorld) EcsStorages() []SaveStorage {
	out := make([]SaveStorage, len(w.names))
	for i, name := range w.names {
		out[i] = SaveStorage{Name: name}
	}
	return out
}
func (w *namedTestWorld) EcsPack(*SaveFilter) {}
func (w *namedTestWorld) EcsSave(enc Encoder, _ *SaveFilter) error {
	for _, name := range w.names {
		if err := enc.Encode(w.values[name]); err != nil {
			return err
		}
	}
	return nil
}
func (w *namedTestWorld) EcsLoad(dec Decoder, remap *IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}
func (w *namedTestWorld) EcsLoadNamed(dec Decoder, _ *IdRemap, saved []SaveStorage) (func(), error) {
	seen := map[string]bool{}
	commits := []func(){}
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ErrInvalidSave
		}
		seen[st.Name] = true
		var v string
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		commits = append(commits, func() { w.values[st.Name] = v })
	}
	for _, name := range w.names {
		if !seen[name] {
			commits = append(commits, func() { w.values[name] = "" })
		}
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
}

func TestLoadAllowsAddedStorage(t *testing.T) {
	id := RegisterWorld("ecs.test/named")
	old := &namedTestWorld{id: id, names: []string{"A"}, values: map[string]string{"A": "old"}}
	ClaimWorld(id, old)
	defer ReleaseWorld(id, old)

	var buf bytes.Buffer
	if err := Save(gobex.NewEncoder(&buf), old); err != nil {
		t.Fatalf("Save: %v", err)
	}

	ReleaseWorld(id, old)
	next := &namedTestWorld{id: id, names: []string{"A", "B"}, values: map[string]string{"B": "live"}}
	ClaimWorld(id, next)
	defer ReleaseWorld(id, next)

	if err := Load(gobex.NewDecoder(&buf), next); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if next.values["A"] != "old" {
		t.Fatalf("A = %q, want old", next.values["A"])
	}
	if next.values["B"] != "" {
		t.Fatalf("added storage B = %q, want reset", next.values["B"])
	}
}

func TestLoadRejectsMissingStorage(t *testing.T) {
	id := RegisterWorld("ecs.test/named")
	old := &namedTestWorld{id: id, names: []string{"A", "B"}, values: map[string]string{"A": "a", "B": "b"}}
	ClaimWorld(id, old)
	defer ReleaseWorld(id, old)

	var buf bytes.Buffer
	if err := Save(gobex.NewEncoder(&buf), old); err != nil {
		t.Fatalf("Save: %v", err)
	}

	ReleaseWorld(id, old)
	next := &namedTestWorld{id: id, names: []string{"A"}, values: map[string]string{"A": "live"}}
	ClaimWorld(id, next)
	defer ReleaseWorld(id, next)

	if err := Load(gobex.NewDecoder(&buf), next); err == nil {
		t.Fatal("Load accepted a save with a removed storage")
	}
	if next.values["A"] != "live" {
		t.Fatalf("world changed on a rejected save: %q", next.values["A"])
	}
}
