package demo

import (
	"ecs"
)

func (w *DemoWorld) DemoQuery() ecs.Seq[DemoQuery] {
	return func(yield func(DemoQuery) bool) {
		for e := range w.DemoEntity.Enum() {
			if !(e.Data == nil || e.When == nil) {
				if !yield(DemoQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Data: e.Data,
					When: e.When,
				}) {
					return
				}
			}
		}
	}
}

func (w *MultiWorld) SharedQuery() ecs.Seq[SharedQuery] {
	return func(yield func(SharedQuery) bool) {
		for e := range w.Alpha.Enum() {
			if !(e.Pos == nil) {
				if !yield(SharedQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Pos: e.Pos,
				}) {
					return
				}
			}
		}
		for e := range w.Beta.Enum() {
			if !(e.Pos == nil) {
				if !yield(SharedQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Pos: e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func (w *ScreenWorld) ScreenQuery() ecs.Seq[ScreenQuery] {
	return func(yield func(ScreenQuery) bool) {
		for e := range w.PlainScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  e.View,
					Model: e.Model,
				}) {
					return
				}
			}
		}
		for e := range w.SubScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  &e.View.ScreenView,
					Model: &e.Model.ScreenModel,
				}) {
					return
				}
			}
		}
		for e := range w.DeepScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  &e.View.SubScreenView.ScreenView,
					Model: &e.Model.ScreenModel,
				}) {
					return
				}
			}
		}
	}
}
