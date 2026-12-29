package runs

import (
	"ecs"
)

func (w *RunsWorld) SmallQuery() ecs.Seq[SmallQuery] {
	return func(yield func(SmallQuery) bool) {
		for e := range w.Mixed.Enum() {
			if !(e.Small == nil) {
				if !yield(SmallQuery{
					Query: ecs.Query{Id: e.Id},
					Small: e.Small,
				}) {
					return
				}
			}
		}
		for e := range w.Heir.Enum() {
			if !(e.Small == nil) {
				if !yield(SmallQuery{
					Query: ecs.Query{Id: e.Id},
					Small: e.Small,
				}) {
					return
				}
			}
		}
		for e := range w.Lone.Enum() {
			if !(e.Small == nil) {
				if !yield(SmallQuery{
					Query: ecs.Query{Id: e.Id},
					Small: e.Small,
				}) {
					return
				}
			}
		}
	}
}

func querySource_Heir_local_SmallQuery(w ecs.WorldT, part ecs.Part, yield func(SmallQuery) bool) {
	s, ok := ecs.StorageFor(w, Heir_Type.Id).(*HeirStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Small == nil) {
			if !yield(SmallQuery{
				Query: ecs.Query{Id: e.Id},
				Small: e.Small,
			}) {
				return
			}
		}
	}
}

func queryRow_Heir_local_SmallQuery(w ecs.WorldT, id ecs.Id) (row SmallQuery, ok bool) {
	s, found := ecs.StorageFor(w, Heir_Type.Id).(*HeirStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q SmallQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Small == nil) {
		if !yield(SmallQuery{
			Query: ecs.Query{Id: e.Id},
			Small: e.Small,
		}) {
			return
		}
	}
	return
}

func querySource_Lone_local_SmallQuery(w ecs.WorldT, part ecs.Part, yield func(SmallQuery) bool) {
	s, ok := ecs.StorageFor(w, Lone_Type.Id).(*LoneStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Small == nil) {
			if !yield(SmallQuery{
				Query: ecs.Query{Id: e.Id},
				Small: e.Small,
			}) {
				return
			}
		}
	}
}

func queryRow_Lone_local_SmallQuery(w ecs.WorldT, id ecs.Id) (row SmallQuery, ok bool) {
	s, found := ecs.StorageFor(w, Lone_Type.Id).(*LoneStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q SmallQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Small == nil) {
		if !yield(SmallQuery{
			Query: ecs.Query{Id: e.Id},
			Small: e.Small,
		}) {
			return
		}
	}
	return
}

func querySource_Mixed_local_SmallQuery(w ecs.WorldT, part ecs.Part, yield func(SmallQuery) bool) {
	s, ok := ecs.StorageFor(w, Mixed_Type.Id).(*MixedStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Small == nil) {
			if !yield(SmallQuery{
				Query: ecs.Query{Id: e.Id},
				Small: e.Small,
			}) {
				return
			}
		}
	}
}

func queryRow_Mixed_local_SmallQuery(w ecs.WorldT, id ecs.Id) (row SmallQuery, ok bool) {
	s, found := ecs.StorageFor(w, Mixed_Type.Id).(*MixedStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q SmallQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Small == nil) {
		if !yield(SmallQuery{
			Query: ecs.Query{Id: e.Id},
			Small: e.Small,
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
	ecs.RegisterQueryEntity(Bare_Type.Id)
	ecs.RegisterQueryEntity(Heir_Type.Id)
	ecs.RegisterQueryEntity(Lone_Type.Id)
	ecs.RegisterQueryEntity(Mixed_Type.Id)
	if ecs.RegisterQueryPart(Heir_Type.Id, querySource_Heir_local_SmallQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Heir_Type.Id, queryRow_Heir_local_SmallQuery)
	if ecs.RegisterQueryPart(Lone_Type.Id, querySource_Lone_local_SmallQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Lone_Type.Id, queryRow_Lone_local_SmallQuery)
	if ecs.RegisterQueryPart(Mixed_Type.Id, querySource_Mixed_local_SmallQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Mixed_Type.Id, queryRow_Mixed_local_SmallQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
