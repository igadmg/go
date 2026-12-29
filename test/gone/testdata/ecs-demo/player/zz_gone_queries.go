package player

import (
	"ecs"
)

func (w *PlayerWorld) PlayerQuery() ecs.Seq[PlayerQuery] {
	return func(yield func(PlayerQuery) bool) {
		for e := range w.Player.Enum() {
			if !(e.Stats == nil || e.Pos == nil) {
				if !yield(PlayerQuery{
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

func querySource_Player_local_PlayerQuery(w ecs.WorldT, part ecs.Part, yield func(PlayerQuery) bool) {
	s, ok := ecs.StorageFor(w, Player_Type.Id).(*PlayerStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Stats == nil || e.Pos == nil) {
			if !yield(PlayerQuery{
				Query: ecs.Query{Id: e.Id},
				Stats: e.Stats,
				Pos:   e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_Player_local_PlayerQuery(w ecs.WorldT, id ecs.Id) (row PlayerQuery, ok bool) {
	s, found := ecs.StorageFor(w, Player_Type.Id).(*PlayerStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q PlayerQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Stats == nil || e.Pos == nil) {
		if !yield(PlayerQuery{
			Query: ecs.Query{Id: e.Id},
			Stats: e.Stats,
			Pos:   e.Pos,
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
	ecs.RegisterQueryEntity(Player_Type.Id)
	if ecs.RegisterQueryPart(Player_Type.Id, querySource_Player_local_PlayerQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Player_Type.Id, queryRow_Player_local_PlayerQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
