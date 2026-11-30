//go:build gone

package other

import (
	"ecs"
)

func (w *OtherWorld) ThingQuery() ecs.Seq[ThingQuery] {
	return func(yield func(ThingQuery) bool) {
		for e := range w.Thing.Enum() {
			if !(e.Data == nil) {
				if !yield(ThingQuery{
					Query: ecs.Query{Id: e.Id},
					Data:  e.Data,
				}) {
					return
				}
			}
		}
	}
}

func (w *WidgetWorld) ThingQuery() ecs.Seq[ThingQuery] {
	return func(yield func(ThingQuery) bool) {
		for e := range w.Gadget.Enum() {
			if !(e.Power == nil) {
				if !yield(ThingQuery{
					Query: ecs.Query{Id: e.Id},
					Data:  e.Power,
				}) {
					return
				}
			}
		}
	}
}
