// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package net is the transport-neutral runtime of the net generator.
//
// The generated Rpc_Register function builds a table from an entity type id
// and an rpc method id to a function that takes the decoded parameters, finds
// the entity by its ecs.Id and calls the method. The actual codec and transport
// are engine concerns: Codec is opaque here and the caller owns the wire
// format.
package net

import (
	"errors"
	"fmt"
	"hash/fnv"
	"reflect"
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

// ErrStaleIds is the answer to a call that carries an id epoch other than
// the current one (ecs.IdEpoch): the peer packed or loaded its worlds
// since it handed out the id, so the id may name another entity now. The
// caller drops its ids of that peer and asks it for a sync (D80).
var ErrStaleIds = errors.New("net: the call carries ids of an older id epoch: the peer renumbered its entities; resync")

// ErrNoRpc is the answer to a call of an entity type or rpc method this
// peer does not have, or of an entity it cannot find.
var ErrNoRpc = errors.New("net: no such rpc or entity")

// ErrNoCaller is the answer of a Remote proxy that has no transport: the
// call went nowhere.
var ErrNoCaller = errors.New("net: the remote proxy has no caller (RemoteCaller)")

// CheckEpoch returns ErrStaleIds when epoch, sent with a call, is not the
// current id epoch of this process (D80).
func CheckEpoch(epoch uint64) error {
	if epoch != ecs.IdEpoch() {
		return ErrStaleIds
	}
	return nil
}

// Dispatch runs one incoming call: it refuses a call of an older id epoch
// (CheckEpoch), then calls the rpc method of the entity type of id. A
// transport calls it on the goroutine that may touch the worlds.
func (m RpcTypeFuncsMap) Dispatch(epoch uint64, id ecs.Id, method int, data any) (any, error) {
	if err := CheckEpoch(epoch); err != nil {
		return nil, err
	}
	fn := m[id.GetType()][method]
	if fn == nil {
		return nil, ErrNoRpc
	}
	res, ok := fn(id, data)
	if !ok {
		return nil, ErrNoRpc
	}
	return res, nil
}

// Merge adds the tables of other packages' Rpc_Register to m, so one table
// dispatches the calls of every package. The methods of an entity type that
// both have are joined. A nil m becomes a new table.
func (m *RpcTypeFuncsMap) Merge(others ...RpcTypeFuncsMap) {
	if *m == nil {
		*m = RpcTypeFuncsMap{}
	}
	for _, o := range others {
		for typ, funcs := range o {
			to := (*m)[typ]
			if to == nil {
				to = RpcFuncsMap{}
				(*m)[typ] = to
			}
			for id, fn := range funcs {
				to[id] = fn
			}
		}
	}
}

// Codec is the caller's codec. The generated code does not encode with it:
// Rpc_Register records the rpc schema hash of its package and the types
// the calls carry (AddType), which the engine registers with its own wire
// codec (Types).
//
// Rpc_Register records the rpc schema hash of its package (Rpc_SchemaHash)
// in the codec. Rpc ids are numbered by method name and continue the ids of
// a base entity, so they shift when a method is added: peers must be built
// from the same rpc schema. A transport sends SchemaHash in its handshake
// and refuses a peer whose hash CheckSchema rejects.
//
// The hash does not cover the numbers of the entity types, which an Id
// carries and Dispatch looks up: ecs.RegisterPackage gives them out in the
// order of registration, so peers must also have the same ECS packages.
type Codec struct {
	schemas map[string]uint64 // package path -> Rpc_SchemaHash
	types   []reflect.Type
	seen    map[reflect.Type]bool
}

// AddType records T, a parameter struct or a result type of an rpc method:
// the value a call carries. The parameter structs are unexported, so only
// the generated Rpc_Register of their package can name them. A nil codec
// records nothing.
func AddType[T any](c *Codec) {
	if c == nil {
		return
	}
	t := reflect.TypeFor[T]()
	if c.seen[t] {
		return
	}
	if c.seen == nil {
		c.seen = map[reflect.Type]bool{}
	}
	c.seen[t] = true
	c.types = append(c.types, t)
}

// Types returns the recorded types in the order Rpc_Register added them:
// the order is the same on peers built from the same code.
func (c *Codec) Types() []reflect.Type {
	if c == nil {
		return nil
	}
	return append([]reflect.Type(nil), c.types...)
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
// the result. The transport owns the wire format; it sends epoch with the
// call, and the peer refuses it with ErrStaleIds when its ids have changed
// since (RpcTypeFuncsMap.Dispatch, D80).
type RemoteCaller interface {
	Call(id ecs.Id, epoch uint64, method int, params any) (any, error)
}

// Remote is the common state of a generated Remote_<Entity> proxy. Generated
// methods only marshal their parameters and call Caller.Call.
//
// Epoch is the id epoch of the peer (its ecs.IdEpoch) when it handed out
// Id: the transport sets both from the peer's sync. A call is sent with
// it, and a peer whose epoch has moved on answers ErrStaleIds instead of
// reaching another entity: the proxy's ids are then refreshed by a new
// sync (D80).
type Remote struct {
	Id     ecs.Id
	Epoch  uint64
	Caller RemoteCaller
}

// EcsRemapIds rewrites the id of the proxy when a component holds one (a
// pack or a load, D60/D62). fn keeps a remote id: an id of another peer
// changes only when that peer says so.
func (r *Remote) EcsRemapIds(fn func(ecs.Id) ecs.Id) { r.Id = fn(r.Id) }

// EcsCloneIds does nothing: a Remote is a value.
func (r *Remote) EcsCloneIds() {}

// Call sends one call through Caller; a proxy without one answers
// ErrNoCaller.
func (r Remote) Call(method int, params any) (any, error) {
	if r.Caller == nil {
		return nil, ErrNoCaller
	}
	return r.Caller.Call(r.Id, r.Epoch, method, params)
}
