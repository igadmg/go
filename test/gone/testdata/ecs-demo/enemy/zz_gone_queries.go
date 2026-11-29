//go:build gone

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
