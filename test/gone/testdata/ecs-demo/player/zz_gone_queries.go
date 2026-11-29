//go:build gone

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
