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

import "ecs"

// RpcFunc dispatches one rpc call. data is the decoded parameter struct, or
// nil for a method without parameters.
type RpcFunc func(id ecs.Id, data any) (any, bool)

// RpcFuncsMap maps an rpc method id to its dispatcher.
type RpcFuncsMap map[int]RpcFunc

// RpcTypeFuncsMap maps an entity type id to the rpc methods of that type.
type RpcTypeFuncsMap map[ecs.TypeT]RpcFuncsMap

// Codec is the caller's codec. The generated code does not inspect it; it is
// passed through so an engine can register parameter and result types.
type Codec struct{}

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
