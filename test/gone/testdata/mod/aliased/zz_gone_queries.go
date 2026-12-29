package aliased

import (
	"ecs"
	q0 "gone.test/demo/aliased/orig"
)

func (w *Map) Q() ecs.Seq[Q] {
	return func(yield func(Q) bool) {
		for e := range w.ByComp.Enum() {
			if !(e.Pos == nil || e.HP == nil) {
				if !yield(Q{
					Query: ecs.Query{Id: e.Id},
					Pos:   e.Pos,
					HP:    e.HP,
				}) {
					return
				}
			}
		}
		for e := range w.ByLocal.Enum() {
			if !(e.Pos == nil || e.HP == nil) {
				if !yield(Q{
					Query: ecs.Query{Id: e.Id},
					Pos:   e.Pos,
					HP:    e.HP,
				}) {
					return
				}
			}
		}
	}
}

func (w *Map) AnyPos() ecs.Seq[q0.AnyPos] {
	return func(yield func(q0.AnyPos) bool) {
		for e := range w.ByComp.Enum() {
			if !(e.Pos == nil) {
				if !yield(q0.AnyPos{
					Query: ecs.Query{Id: e.Id},
					Pos:   e.Pos,
				}) {
					return
				}
			}
		}
		for e := range w.ByLocal.Enum() {
			if !(e.Pos == nil) {
				if !yield(q0.AnyPos{
					Query: ecs.Query{Id: e.Id},
					Pos:   e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func querySource_ByComp_local_Q(w ecs.WorldT, part ecs.Part, yield func(Q) bool) {
	s, ok := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil || e.HP == nil) {
			if !yield(Q{
				Query: ecs.Query{Id: e.Id},
				Pos:   e.Pos,
				HP:    e.HP,
			}) {
				return
			}
		}
	}
}

func queryRow_ByComp_local_Q(w ecs.WorldT, id ecs.Id) (row Q, ok bool) {
	s, found := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Q) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil || e.HP == nil) {
		if !yield(Q{
			Query: ecs.Query{Id: e.Id},
			Pos:   e.Pos,
			HP:    e.HP,
		}) {
			return
		}
	}
	return
}

func querySource_ByLocal_local_Q(w ecs.WorldT, part ecs.Part, yield func(Q) bool) {
	s, ok := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil || e.HP == nil) {
			if !yield(Q{
				Query: ecs.Query{Id: e.Id},
				Pos:   e.Pos,
				HP:    e.HP,
			}) {
				return
			}
		}
	}
}

func queryRow_ByLocal_local_Q(w ecs.WorldT, id ecs.Id) (row Q, ok bool) {
	s, found := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Q) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil || e.HP == nil) {
		if !yield(Q{
			Query: ecs.Query{Id: e.Id},
			Pos:   e.Pos,
			HP:    e.HP,
		}) {
			return
		}
	}
	return
}

func querySource_ByComp_q0_AnyPos(w ecs.WorldT, part ecs.Part, yield func(q0.AnyPos) bool) {
	s, ok := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil) {
			if !yield(q0.AnyPos{
				Query: ecs.Query{Id: e.Id},
				Pos:   e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_ByComp_q0_AnyPos(w ecs.WorldT, id ecs.Id) (row q0.AnyPos, ok bool) {
	s, found := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q q0.AnyPos) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil) {
		if !yield(q0.AnyPos{
			Query: ecs.Query{Id: e.Id},
			Pos:   e.Pos,
		}) {
			return
		}
	}
	return
}

func querySource_ByLocal_q0_AnyPos(w ecs.WorldT, part ecs.Part, yield func(q0.AnyPos) bool) {
	s, ok := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil) {
			if !yield(q0.AnyPos{
				Query: ecs.Query{Id: e.Id},
				Pos:   e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_ByLocal_q0_AnyPos(w ecs.WorldT, id ecs.Id) (row q0.AnyPos, ok bool) {
	s, found := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q q0.AnyPos) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil) {
		if !yield(q0.AnyPos{
			Query: ecs.Query{Id: e.Id},
			Pos:   e.Pos,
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
	ecs.RegisterQueryEntity(ByComp_Type.Id)
	ecs.RegisterQueryEntity(ByLocal_Type.Id)
	if ecs.RegisterQueryPart(ByComp_Type.Id, querySource_ByComp_local_Q) {
		registered = true
	}
	ecs.RegisterQueryRow(ByComp_Type.Id, queryRow_ByComp_local_Q)
	if ecs.RegisterQueryPart(ByLocal_Type.Id, querySource_ByLocal_local_Q) {
		registered = true
	}
	ecs.RegisterQueryRow(ByLocal_Type.Id, queryRow_ByLocal_local_Q)
	if ecs.RegisterQueryPart(ByComp_Type.Id, querySource_ByComp_q0_AnyPos) {
		registered = true
	}
	ecs.RegisterQueryRow(ByComp_Type.Id, queryRow_ByComp_q0_AnyPos)
	if ecs.RegisterQueryPart(ByLocal_Type.Id, querySource_ByLocal_q0_AnyPos) {
		registered = true
	}
	ecs.RegisterQueryRow(ByLocal_Type.Id, queryRow_ByLocal_q0_AnyPos)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
