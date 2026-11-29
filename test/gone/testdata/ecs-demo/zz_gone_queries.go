//go:build gone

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
