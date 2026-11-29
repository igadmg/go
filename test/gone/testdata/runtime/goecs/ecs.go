// Package ecs is a minimal stand-in for the real ECS runtime. It exists only
// so that GONE compiler tests can type-check and build lowered code without
// network access or the mengine module.
package ecs

// MetaTag is embedded by generated declarations to carry ecs tags.
type MetaTag struct{}

// Archetype is the base embedded by entities.
type Archetype struct {
	Id int
}

// Query is the base embedded by queries.
type Query struct{}
