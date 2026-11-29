package ecs

type ArchetypeI[T any] interface {
	Allocate() T
}

type Archetype struct {
	Id Id
}

func (a Archetype) GetId() Id {
	return a.Id
}
