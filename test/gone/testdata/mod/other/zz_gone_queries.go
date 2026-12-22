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

func querySource_Gadget_local_ThingQuery(w ecs.WorldT, yield func(ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Gadget_Type.Id).(*GadgetStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

func querySource_Thing_local_ThingQuery(w ecs.WorldT, yield func(ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Thing_Type.Id).(*ThingStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	if ecs.RegisterQuery(querySource_Gadget_local_ThingQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Thing_local_ThingQuery) {
		registered = true
	}

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
