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

func querySource_Stone_local_Bare(w ecs.WorldT, part ecs.Part, yield func(Bare) bool) {
	s, ok := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Stone_local_Bare(w ecs.WorldT, id ecs.Id) (row Bare, ok bool) {
	s, found := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Bare) bool {
		row, ok = q, true
		return false
	}
	if !(e.Spot == nil) {
		if !yield(Bare{
			Query: ecs.Query{Id: e.Id},
			Spot:  e.Spot,
			Armor: nil,
		}) {
			return
		}
	}
	return
}

func querySource_Walker_local_Goals(w ecs.WorldT, part ecs.Part, yield func(Goals) bool) {
	s, ok := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Walker_local_Goals(w ecs.WorldT, id ecs.Id) (row Goals, ok bool) {
	s, found := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Goals) bool {
		row, ok = q, true
		return false
	}
	if !(e.Goal == nil) {
		if !yield(Goals{
			Query: ecs.Query{Id: e.Id},
			Goal:  e.Goal,
		}) {
			return
		}
	}
	return
}

func querySource_Stone_local_Lifeless(w ecs.WorldT, part ecs.Part, yield func(Lifeless) bool) {
	s, ok := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Stone_local_Lifeless(w ecs.WorldT, id ecs.Id) (row Lifeless, ok bool) {
	s, found := ecs.StorageFor(w, Stone_Type.Id).(*StoneStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Lifeless) bool {
		row, ok = q, true
		return false
	}
	if !(e.Spot == nil) {
		if !yield(Lifeless{
			Query: ecs.Query{Id: e.Id},
			Spot:  e.Spot,
		}) {
			return
		}
	}
	return
}

func querySource_Walker_local_Places(w ecs.WorldT, part ecs.Part, yield func(Places) bool) {
	s, ok := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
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

func queryRow_Walker_local_Places(w ecs.WorldT, id ecs.Id) (row Places, ok bool) {
	s, found := ecs.StorageFor(w, Walker_Type.Id).(*WalkerStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q Places) bool {
		row, ok = q, true
		return false
	}
	if !(e.Place == nil) {
		if !yield(Places{
			Query: ecs.Query{Id: e.Id},
			Place: e.Place,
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
	ecs.RegisterQueryEntity(Base_Type.Id)
	ecs.RegisterQueryEntity(Hand_Type.Id)
	ecs.RegisterQueryEntity(Heir_Type.Id)
	ecs.RegisterQueryEntity(Heir2_Type.Id)
	ecs.RegisterQueryEntity(Kept_Type.Id)
	ecs.RegisterQueryEntity(Loose_Type.Id)
	ecs.RegisterQueryEntity(Middle_Type.Id)
	ecs.RegisterQueryEntity(Soldier_Type.Id)
	ecs.RegisterQueryEntity(Stone_Type.Id)
	ecs.RegisterQueryEntity(Tank_Type.Id)
	ecs.RegisterQueryEntity(Turret_Type.Id)
	ecs.RegisterQueryEntity(Walker_Type.Id)
	if ecs.RegisterQueryPart(Stone_Type.Id, querySource_Stone_local_Bare) {
		registered = true
	}
	ecs.RegisterQueryRow(Stone_Type.Id, queryRow_Stone_local_Bare)
	if ecs.RegisterQueryPart(Walker_Type.Id, querySource_Walker_local_Goals) {
		registered = true
	}
	ecs.RegisterQueryRow(Walker_Type.Id, queryRow_Walker_local_Goals)
	if ecs.RegisterQueryPart(Stone_Type.Id, querySource_Stone_local_Lifeless) {
		registered = true
	}
	ecs.RegisterQueryRow(Stone_Type.Id, queryRow_Stone_local_Lifeless)
	if ecs.RegisterQueryPart(Walker_Type.Id, querySource_Walker_local_Places) {
		registered = true
	}
	ecs.RegisterQueryRow(Walker_Type.Id, queryRow_Walker_local_Places)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
