package tasks

import (
	"ecs"
)

func querySource_Engine_local_anyQuery(w ecs.WorldT, part ecs.Part, yield func(anyQuery) bool) {
	s, ok := ecs.StorageFor(w, Engine_Type.Id).(*EngineStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Heat == nil) {
			if !yield(anyQuery{
				Query: ecs.Query{Id: e.Id},
				Heat:  e.Heat,
			}) {
				return
			}
		}
	}
}

func queryRow_Engine_local_anyQuery(w ecs.WorldT, id ecs.Id) (row anyQuery, ok bool) {
	s, found := ecs.StorageFor(w, Engine_Type.Id).(*EngineStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q anyQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Heat == nil) {
		if !yield(anyQuery{
			Query: ecs.Query{Id: e.Id},
			Heat:  e.Heat,
		}) {
			return
		}
	}
	return
}

func querySource_Engine_local_heatQuery(w ecs.WorldT, part ecs.Part, yield func(heatQuery) bool) {
	s, ok := ecs.StorageFor(w, Engine_Type.Id).(*EngineStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Heat == nil) {
			if !yield(heatQuery{
				Query: ecs.Query{Id: e.Id},
				Heat:  e.Heat,
			}) {
				return
			}
		}
	}
}

func queryRow_Engine_local_heatQuery(w ecs.WorldT, id ecs.Id) (row heatQuery, ok bool) {
	s, found := ecs.StorageFor(w, Engine_Type.Id).(*EngineStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q heatQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Heat == nil) {
		if !yield(heatQuery{
			Query: ecs.Query{Id: e.Id},
			Heat:  e.Heat,
		}) {
			return
		}
	}
	return
}

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	ecs.RegisterQueryEntity(Engine_Type.Id)
	if ecs.RegisterQueryPart(Engine_Type.Id, querySource_Engine_local_anyQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Engine_Type.Id, queryRow_Engine_local_anyQuery)
	if ecs.RegisterQueryPart(Engine_Type.Id, querySource_Engine_local_heatQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Engine_Type.Id, queryRow_Engine_local_heatQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
