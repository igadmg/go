package demo

import (
	"ecs"
	q0 "gone.test/demo/other"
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

func (w *WidgetsWorld) LabelQuery() ecs.Seq[LabelQuery] {
	return func(yield func(LabelQuery) bool) {
		for e := range w.Button.Enum() {
			if !(e.Label == nil) {
				if !yield(LabelQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Label: &e.Label.BigLabel.Label,
				}) {
					return
				}
			}
		}
		for e := range w.Knob.Enum() {
			if !(e.Label == nil) {
				if !yield(LabelQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Label: &e.Label.BigLabel.Label,
				}) {
					return
				}
			}
		}
	}
}

func (w *WidgetsWorld) ThingQuery() ecs.Seq[q0.ThingQuery] {
	return func(yield func(q0.ThingQuery) bool) {
		for e := range w.Knob.Enum() {
			if !(e.Power == nil) {
				if !yield(q0.ThingQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Data: e.Power,
				}) {
					return
				}
			}
		}
	}
}
