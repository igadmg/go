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

func querySource_Gadget_local_ThingQuery(w ecs.WorldT, part ecs.Part, yield func(ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Gadget_Type.Id).(*GadgetStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Gadget_local_ThingQuery(w ecs.WorldT, id ecs.Id) (row ThingQuery, ok bool) {
	s, found := ecs.StorageFor(w, Gadget_Type.Id).(*GadgetStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q ThingQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Power == nil) {
		if !yield(ThingQuery{
			Query: ecs.Query{Id: e.Id},
			Data:  e.Power,
		}) {
			return
		}
	}
	return
}

func querySource_Thing_local_ThingQuery(w ecs.WorldT, part ecs.Part, yield func(ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Thing_Type.Id).(*ThingStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Thing_local_ThingQuery(w ecs.WorldT, id ecs.Id) (row ThingQuery, ok bool) {
	s, found := ecs.StorageFor(w, Thing_Type.Id).(*ThingStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q ThingQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Data == nil) {
		if !yield(ThingQuery{
			Query: ecs.Query{Id: e.Id},
			Data:  e.Data,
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
	ecs.RegisterQueryEntity(Gadget_Type.Id)
	ecs.RegisterQueryEntity(Thing_Type.Id)
	ecs.RegisterQueryEntity(Widget_Type.Id)
	if ecs.RegisterQueryPart(Gadget_Type.Id, querySource_Gadget_local_ThingQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Gadget_Type.Id, queryRow_Gadget_local_ThingQuery)
	if ecs.RegisterQueryPart(Thing_Type.Id, querySource_Thing_local_ThingQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Thing_Type.Id, queryRow_Thing_local_ThingQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
