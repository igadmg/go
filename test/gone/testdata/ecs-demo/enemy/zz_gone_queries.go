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

func querySource_Enemy_local_EnemyQuery(w ecs.WorldT, yield func(EnemyQuery) bool) {
	s, ok := ecs.StorageFor(w, Enemy_Type.Id).(*EnemyStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	if ecs.RegisterQuery(querySource_Enemy_local_EnemyQuery) {
		registered = true
	}

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
