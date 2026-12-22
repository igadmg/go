package valid

import (
	"ecs"
)

func (w *Field) Bare() ecs.Seq[Bare] {
	return func(yield func(Bare) bool) {
		for e := range w.Stone.Enum() {
			if !(e.Spot == nil) {
				if !yield(Bare{
					Query: ecs.Query{Id: e.Id},
					Spot:  e.Spot,
					Armor: nil,
				}) {
					return
				}
			}
		}
	}
}

func (w *Field) Lifeless() ecs.Seq[Lifeless] {
	return func(yield func(Lifeless) bool) {
		for e := range w.Stone.Enum() {
			if !(e.Spot == nil) {
				if !yield(Lifeless{
					Query: ecs.Query{Id: e.Id},
					Spot:  e.Spot,
				}) {
					return
				}
			}
		}
	}
}

func (w *Road) Goals() ecs.Seq[Goals] {
	return func(yield func(Goals) bool) {
		for e := range w.Walker.Enum() {
			if !(e.Goal == nil) {
				if !yield(Goals{
					Query: ecs.Query{Id: e.Id},
					Goal:  e.Goal,
				}) {
					return
				}
			}
		}
	}
}

func (w *Road) Places() ecs.Seq[Places] {
	return func(yield func(Places) bool) {
		for e := range w.Walker.Enum() {
			if !(e.Place == nil) {
				if !yield(Places{
					Query: ecs.Query{Id: e.Id},
					Place: e.Place,
				}) {
					return
				}
			}
		}
	}
}

func querySource_Stone_local_Bare(w ecs.WorldT, yield func(Bare) bool) {
	s, ok := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
		if !(e.Spot == nil) {
			if !yield(Bare{
				Query: ecs.Query{Id: e.Id},
				Spot:  e.Spot,
				Armor: nil,
			}) {
				return
			}
		}
	}
}

func querySource_Walker_local_Goals(w ecs.WorldT, yield func(Goals) bool) {
	s, ok := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
		if !(e.Goal == nil) {
			if !yield(Goals{
				Query: ecs.Query{Id: e.Id},
				Goal:  e.Goal,
			}) {
				return
			}
		}
	}
}

func querySource_Stone_local_Lifeless(w ecs.WorldT, yield func(Lifeless) bool) {
	s, ok := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
		if !(e.Spot == nil) {
			if !yield(Lifeless{
				Query: ecs.Query{Id: e.Id},
				Spot:  e.Spot,
			}) {
				return
			}
		}
	}
}

func querySource_Walker_local_Places(w ecs.WorldT, yield func(Places) bool) {
	s, ok := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !ok {
		return
	}

	for e := range s.Enum() {
		if !(e.Place == nil) {
			if !yield(Places{
				Query: ecs.Query{Id: e.Id},
				Place: e.Place,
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
	if ecs.RegisterQuery(querySource_Stone_local_Bare) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Walker_local_Goals) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Stone_local_Lifeless) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Walker_local_Places) {
		registered = true
	}

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
