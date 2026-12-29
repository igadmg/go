package enemy

import (
	"ecs"
)

func (w *EnemyWorld) EnemyQuery() ecs.Seq[EnemyQuery] {
	return func(yield func(EnemyQuery) bool) {
		for e := range w.Enemy.Enum() {
			if !(e.Health == nil || e.Pos == nil) {
				if !yield(EnemyQuery{
					Query:  ecs.Query{Id: e.Id},
					Health: e.Health,
					Pos:    e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func querySource_Enemy_local_EnemyQuery(w ecs.WorldT, part ecs.Part, yield func(EnemyQuery) bool) {
	s, ok := ecs.StorageFor(w, Enemy_Type.Id).(*EnemyStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Health == nil || e.Pos == nil) {
			if !yield(EnemyQuery{
				Query:  ecs.Query{Id: e.Id},
				Health: e.Health,
				Pos:    e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_Enemy_local_EnemyQuery(w ecs.WorldT, id ecs.Id) (row EnemyQuery, ok bool) {
	s, found := ecs.StorageFor(w, Enemy_Type.Id).(*EnemyStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q EnemyQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Health == nil || e.Pos == nil) {
		if !yield(EnemyQuery{
			Query:  ecs.Query{Id: e.Id},
			Health: e.Health,
			Pos:    e.Pos,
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
	ecs.RegisterQueryEntity(Enemy_Type.Id)
	if ecs.RegisterQueryPart(Enemy_Type.Id, querySource_Enemy_local_EnemyQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Enemy_Type.Id, queryRow_Enemy_local_EnemyQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
