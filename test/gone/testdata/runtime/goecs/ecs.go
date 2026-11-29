// Package ecs is a minimal stand-in for the real ECS runtime. It exists only
// so that GONE compiler tests can type-check and build lowered/generated code
// without network access or the mengine module.
package ecs

import "time"

// Id is an entity identifier.
type Id int

// MetaTag is embedded by generated declarations to carry ecs tags.
type MetaTag struct{}

// Archetype is the base embedded by entities.
type Archetype struct {
	Id Id
}

// Query is the base embedded by queries.
type Query struct {
	Id Id
}

// System is the base embedded by systems. The real goecs type stores a phase
// and provides Phase/SetPhase.
type System struct {
	phase int
}

func (s *System) Phase() int     { return s.phase }
func (s *System) SetPhase(p int) { s.phase = p }

// SystemI is the interface generated system assertions check.
type SystemI interface {
	Phase() int
	SetPhase(phase int)
	Update(dt time.Duration)
	Defer()
}
