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

func querySource_Player_local_PlayerQuery(w ecs.WorldT, yield func(PlayerQuery) bool) {
	s, ok := ecs.StorageFor(w, Player_Type.Id).(*PlayerStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	if ecs.RegisterQuery(querySource_Player_local_PlayerQuery) {
		registered = true
	}

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
