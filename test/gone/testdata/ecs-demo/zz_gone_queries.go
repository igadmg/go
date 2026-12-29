package main

import (
	"ecs"
	q0 "gone.test/ecsdemo/enemy"
	q1 "gone.test/ecsdemo/player"
)

func (w *MainWorld) MoverQuery() ecs.Seq[MoverQuery] {
	return func(yield func(MoverQuery) bool) {
		for e := range w.Mover.Enum() {
			if !(e.Name == nil || e.Pos == nil || e.Vel == nil || e.Target == nil) {
				if !yield(MoverQuery{
					Query:  ecs.Query{Id: e.Id},
					Name:   e.Name,
					Pos:    e.Pos,
					Vel:    e.Vel,
					Target: e.Target,
				}) {
					return
				}
			}
		}
	}
}

func (w *MainWorld) EnemyQuery() ecs.Seq[q0.EnemyQuery] {
	return func(yield func(q0.EnemyQuery) bool) {
		for e := range w.Soldier.Enum() {
			if !(e.Health == nil || e.Pos == nil) {
				if !yield(q0.EnemyQuery{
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

func (w *MainWorld) PlayerQuery() ecs.Seq[q1.PlayerQuery] {
	return func(yield func(q1.PlayerQuery) bool) {
		for e := range w.Player.Enum() {
			if !(e.Stats == nil || e.Pos == nil) {
				if !yield(q1.PlayerQuery{
					Query: ecs.Query{Id: e.Id},
					Stats: e.Stats,
					Pos:   e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func querySource_Mover_local_MoverQuery(w ecs.WorldT, part ecs.Part, yield func(MoverQuery) bool) {
	s, ok := ecs.StorageFor(w, Mover_Type.Id).(*MoverStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Name == nil || e.Pos == nil || e.Vel == nil || e.Target == nil) {
			if !yield(MoverQuery{
				Query:  ecs.Query{Id: e.Id},
				Name:   e.Name,
				Pos:    e.Pos,
				Vel:    e.Vel,
				Target: e.Target,
			}) {
				return
			}
		}
	}
}

func queryRow_Mover_local_MoverQuery(w ecs.WorldT, id ecs.Id) (row MoverQuery, ok bool) {
	s, found := ecs.StorageFor(w, Mover_Type.Id).(*MoverStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q MoverQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Name == nil || e.Pos == nil || e.Vel == nil || e.Target == nil) {
		if !yield(MoverQuery{
			Query:  ecs.Query{Id: e.Id},
			Name:   e.Name,
			Pos:    e.Pos,
			Vel:    e.Vel,
			Target: e.Target,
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
	ecs.RegisterQueryEntity(Mover_Type.Id)
	if ecs.RegisterQueryPart(Mover_Type.Id, querySource_Mover_local_MoverQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Mover_Type.Id, queryRow_Mover_local_MoverQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
