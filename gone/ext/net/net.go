// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package net is the transport-neutral runtime of the net generator.
//
// The generated Rpc_Register function builds a table from an entity type id
// and an rpc method id to a function that decodes parameters, finds the
// entity by its ecs.Id and calls the method. The actual codec and transport
// are engine concerns: Codec is opaque here and the caller owns the wire
// format.
package net

import (
	"fmt"
	"hash/fnv"
	"sort"

	"ecs"
)

// RpcFunc dispatches one rpc call. data is the decoded parameter struct, or
// nil for a method without parameters.
type RpcFunc func(id ecs.Id, data any) (any, bool)

// RpcFuncsMap maps an rpc method id to its dispatcher.
type RpcFuncsMap map[int]RpcFunc

// RpcTypeFuncsMap maps an entity type id to the rpc methods of that type.
type RpcTypeFuncsMap map[ecs.TypeT]RpcFuncsMap

// Codec is the caller's codec. The generated code does not inspect it; it is
// passed through so an engine can register parameter and result types.
//
// Rpc_Register records the rpc schema hash of its package (Rpc_SchemaHash)
// in the codec. Rpc ids are numbered by method name and continue the ids of
// a base entity, so they shift when a method is added: peers must be built
// from the same rpc schema. A transport sends SchemaHash in its handshake
// and refuses a peer whose hash CheckSchema rejects.
type Codec struct {
	schemas map[string]uint64 // package path -> Rpc_SchemaHash
}

// AddSchema records the rpc schema hash of the package pkg. A nil codec
// records nothing.
func (c *Codec) AddSchema(pkg string, hash uint64) {
	if c == nil {
		return
	}
	if c.schemas == nil {
		c.schemas = map[string]uint64{}
	}
	c.schemas[pkg] = hash
}

// Schemas returns a copy of the recorded schema hashes by package path.
func (c *Codec) Schemas() map[string]uint64 {
	out := map[string]uint64{}
	if c != nil {
		for k, v := range c.schemas {
			out[k] = v
		}
	}
	return out
}

// SchemaHash returns the FNV-64a hash of all recorded package schemas, in
// package path order. It is what a peer sends in its handshake.
func (c *Codec) SchemaHash() uint64 {
	h := fnv.New64a()
	if c != nil {
		paths := make([]string, 0, len(c.schemas))
		for p := range c.schemas {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			fmt.Fprintf(h, "%s=%016x\n", p, c.schemas[p])
		}
	}
	return h.Sum64()
}

// CheckSchema compares the SchemaHash a peer sent in its handshake with this
// codec's. A mismatch means the peers were built from different rpc schemas
// and would misroute calls: the connection must be refused.
func (c *Codec) CheckSchema(peer uint64) error {
	if local := c.SchemaHash(); local != peer {
		return fmt.Errorf("net: rpc schema mismatch: local %#016x, peer %#016x; peers must be built from the same rpc schema", local, peer)
	}
	return nil
}

// RemoteCaller sends one rpc call to an entity on another peer and decodes
// the result. The transport owns the wire format.
type RemoteCaller interface {
	Call(id ecs.Id, method int, params any) (any, error)
}

// Remote is the common state of a generated Remote_<Entity> proxy. Generated
// methods only marshal their parameters and call Caller.Call.
type Remote struct {
	Id     ecs.Id
	Caller RemoteCaller
}

// EcsRemapIds rewrites the id of the proxy when a component holds one (a
// pack or a load, D60/D62). fn keeps a remote id: an id of another peer
// changes only when that peer says so.
func (r *Remote) EcsRemapIds(fn func(ecs.Id) ecs.Id) { r.Id = fn(r.Id) }

// EcsCloneIds does nothing: a Remote is a value.
func (r *Remote) EcsCloneIds() {}

func (r Remote) Call(method int, params any) (any, error) {
	if r.Caller == nil {
		return nil, nil
	}
	return r.Caller.Call(r.Id, method, params)
}
