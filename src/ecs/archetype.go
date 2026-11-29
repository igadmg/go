package ecs

type ArchetypeI[T any] interface {
	Allocate() T
}

type Archetype struct {
	Id  Id
	Age AgeT
}

func (a Archetype) GetId() Id {
	return a.Id
}

func (a Archetype) GetAge() AgeT {
	return a.Age
}
