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

func querySource_ByComp_local_Q(w ecs.WorldT, yield func(Q) bool) {
	s, ok := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

func querySource_ByLocal_local_Q(w ecs.WorldT, yield func(Q) bool) {
	s, ok := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

func querySource_ByComp_q0_AnyPos(w ecs.WorldT, yield func(q0.AnyPos) bool) {
	s, ok := ecs.StorageFor(w, ByComp_Type.Id).(*ByCompStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

func querySource_ByLocal_q0_AnyPos(w ecs.WorldT, yield func(q0.AnyPos) bool) {
	s, ok := ecs.StorageFor(w, ByLocal_Type.Id).(*ByLocalStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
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

// RegisterQueries registers every query source of this package. The global
// query phase runs it once, after the main world is installed.
func RegisterQueries() bool {
	registered := false
	if ecs.RegisterQuery(querySource_ByComp_local_Q) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_ByLocal_local_Q) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_ByComp_q0_AnyPos) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_ByLocal_q0_AnyPos) {
		registered = true
	}

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
