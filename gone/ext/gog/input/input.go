// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package input is the runtime contract for gog:"input" schemes.
//
// The generator only knows the shape of a scheme and its items; the engine
// that actually creates key/mouse/gesture entities implements Item handling.
// This keeps the input DSL outside the GONE language and outside the compiler.
package input

// Scheme is one input scheme (desktop, laptop, phone, ...).
type Scheme interface {
	BaseScheme() Scheme
	Init()
	Prepare()
	Layout(area any)
	Rebuild()
	Defer()
}

// Base is embedded in every generated scheme. It carries the scheme name and
// the screen entity value.
type Base[T any] struct {
	Name   string
	screen T
	base   Scheme
}

// MakeBase creates the embedded base of a generated scheme.
func MakeBase[T any](name string, screen T) Base[T] {
	return Base[T]{Name: name, screen: screen}
}

// BaseScheme returns the parent scheme, if any.
func (b Base[T]) BaseScheme() Scheme { return b.base }

// Screen returns the entity the scheme belongs to.
func (b Base[T]) Screen() T { return b.screen }

// SetBase links a parent scheme (used by an engine's own scheme hierarchy).
func (b *Base[T]) SetBase(parent Scheme) { b.base = parent }

// Item is one trigger declaration. The engine interprets Kind and Props and
// uses Fn as the callback.
type Item struct {
	Name  string
	Kind  string
	Props map[string]string
	Fn    any
}

// MakeItem creates an item descriptor.
func MakeItem(name, kind string, props map[string]string, fn any) Item {
	return Item{Name: name, Kind: kind, Props: props, Fn: fn}
}

// Component is embedded in an entity's input component. It holds the active
// scheme and forwards lifecycle calls to it.
type Component struct {
	scheme Scheme
}

// SelectInputScheme replaces the active scheme.
func (c *Component) SelectInputScheme(s Scheme) { c.scheme = s }

// EnableInputScheme initializes and prepares the active scheme.
func (c *Component) EnableInputScheme() {
	if c.scheme == nil {
		return
	}
	c.scheme.Init()
	c.scheme.Prepare()
}

// DisableInputScheme defers the active scheme.
func (c *Component) DisableInputScheme() {
	if c.scheme != nil {
		c.scheme.Defer()
	}
}

// RebuildInputScheme rebuilds item descriptors of the active scheme.
func (c *Component) RebuildInputScheme() {
	if c.scheme != nil {
		c.scheme.Rebuild()
	}
}

// Layout forwards a layout area to the active scheme.
func (c *Component) Layout(area any) {
	if c.scheme != nil {
		c.scheme.Layout(area)
	}
}

// Scheme returns the active scheme.
func (c *Component) Scheme() Scheme { return c.scheme }
