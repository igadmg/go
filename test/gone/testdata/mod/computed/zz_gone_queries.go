package computed

import (
	"ecs"
)

func (w *MapWorld) NoPositionQuery() ecs.Seq[NoPositionQuery] {
	return func(yield func(NoPositionQuery) bool) {
		for e := range w.Rock.Enum() {
			if !(e.Model == nil) {
				if !yield(NoPositionQuery{
					Query: ecs.Query{Id: e.Id},
					Model: e.Model,
				}) {
					return
				}
			}
		}
	}
}

func (w *MapWorld) PositionPointerQuery() ecs.Seq[PositionPointerQuery] {
	return func(yield func(PositionPointerQuery) bool) {
		for e := range w.Unit.Enum() {
			if !(e.Pos == nil) {
				if !yield(PositionPointerQuery{
					Query: ecs.Query{Id: e.Id},
					Pos:   e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func (w *MapWorld) PositionQuery() ecs.Seq[PositionQuery] {
	return func(yield func(PositionQuery) bool) {
		for e := range w.Tile.Enum() {
			if !yield(PositionQuery{
				Query:    ecs.Query{Id: e.Id},
				Position: e.xy,
			}) {
				return
			}
		}
		for e := range w.Door.Enum() {
			if !yield(PositionQuery{
				Query:    ecs.Query{Id: e.Id},
				Position: e.xy,
			}) {
				return
			}
		}
		for e := range w.Unit.Enum() {
			if !(e.Pos == nil) {
				if !yield(PositionQuery{
					Query:    ecs.Query{Id: e.Id},
					Position: *e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func querySource_Rock_local_NoPositionQuery(w ecs.WorldT, part ecs.Part, yield func(NoPositionQuery) bool) {
	s, ok := ecs.StorageFor(w, Rock_Type.Id).(*RockStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Model == nil) {
			if !yield(NoPositionQuery{
				Query: ecs.Query{Id: e.Id},
				Model: e.Model,
			}) {
				return
			}
		}
	}
}

func queryRow_Rock_local_NoPositionQuery(w ecs.WorldT, id ecs.Id) (row NoPositionQuery, ok bool) {
	s, found := ecs.StorageFor(w, Rock_Type.Id).(*RockStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q NoPositionQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Model == nil) {
		if !yield(NoPositionQuery{
			Query: ecs.Query{Id: e.Id},
			Model: e.Model,
		}) {
			return
		}
	}
	return
}

func querySource_Unit_local_PositionPointerQuery(w ecs.WorldT, part ecs.Part, yield func(PositionPointerQuery) bool) {
	s, ok := ecs.StorageFor(w, Unit_Type.Id).(*UnitStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil) {
			if !yield(PositionPointerQuery{
				Query: ecs.Query{Id: e.Id},
				Pos:   e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_Unit_local_PositionPointerQuery(w ecs.WorldT, id ecs.Id) (row PositionPointerQuery, ok bool) {
	s, found := ecs.StorageFor(w, Unit_Type.Id).(*UnitStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q PositionPointerQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil) {
		if !yield(PositionPointerQuery{
			Query: ecs.Query{Id: e.Id},
			Pos:   e.Pos,
		}) {
			return
		}
	}
	return
}

func querySource_Door_local_PositionQuery(w ecs.WorldT, part ecs.Part, yield func(PositionQuery) bool) {
	s, ok := ecs.StorageFor(w, Door_Type.Id).(*DoorStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !yield(PositionQuery{
			Query:    ecs.Query{Id: e.Id},
			Position: e.xy,
		}) {
			return
		}
	}
}

func queryRow_Door_local_PositionQuery(w ecs.WorldT, id ecs.Id) (row PositionQuery, ok bool) {
	s, found := ecs.StorageFor(w, Door_Type.Id).(*DoorStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q PositionQuery) bool {
		row, ok = q, true
		return false
	}
	if !yield(PositionQuery{
		Query:    ecs.Query{Id: e.Id},
		Position: e.xy,
	}) {
		return
	}
	return
}

func querySource_Tile_local_PositionQuery(w ecs.WorldT, part ecs.Part, yield func(PositionQuery) bool) {
	s, ok := ecs.StorageFor(w, Tile_Type.Id).(*TileStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !yield(PositionQuery{
			Query:    ecs.Query{Id: e.Id},
			Position: e.xy,
		}) {
			return
		}
	}
}

func queryRow_Tile_local_PositionQuery(w ecs.WorldT, id ecs.Id) (row PositionQuery, ok bool) {
	s, found := ecs.StorageFor(w, Tile_Type.Id).(*TileStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q PositionQuery) bool {
		row, ok = q, true
		return false
	}
	if !yield(PositionQuery{
		Query:    ecs.Query{Id: e.Id},
		Position: e.xy,
	}) {
		return
	}
	return
}

func querySource_Unit_local_PositionQuery(w ecs.WorldT, part ecs.Part, yield func(PositionQuery) bool) {
	s, ok := ecs.StorageFor(w, Unit_Type.Id).(*UnitStorage)
	if !ok {
		return
	}

	for e := range s.EnumPart(part) {
		if !(e.Pos == nil) {
			if !yield(PositionQuery{
				Query:    ecs.Query{Id: e.Id},
				Position: *e.Pos,
			}) {
				return
			}
		}
	}
}

func queryRow_Unit_local_PositionQuery(w ecs.WorldT, id ecs.Id) (row PositionQuery, ok bool) {
	s, found := ecs.StorageFor(w, Unit_Type.Id).(*UnitStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q PositionQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Pos == nil) {
		if !yield(PositionQuery{
			Query:    ecs.Query{Id: e.Id},
			Position: *e.Pos,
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
	ecs.RegisterQueryEntity(Door_Type.Id)
	ecs.RegisterQueryEntity(Hyper_Type.Id)
	ecs.RegisterQueryEntity(Marker_Type.Id)
	ecs.RegisterQueryEntity(Place_Type.Id)
	ecs.RegisterQueryEntity(Rock_Type.Id)
	ecs.RegisterQueryEntity(Slot_Type.Id)
	ecs.RegisterQueryEntity(Tile_Type.Id)
	ecs.RegisterQueryEntity(Unit_Type.Id)
	ecs.RegisterQueryEntity(Voxel_Type.Id)
	if ecs.RegisterQueryPart(Rock_Type.Id, querySource_Rock_local_NoPositionQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Rock_Type.Id, queryRow_Rock_local_NoPositionQuery)
	if ecs.RegisterQueryPart(Unit_Type.Id, querySource_Unit_local_PositionPointerQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Unit_Type.Id, queryRow_Unit_local_PositionPointerQuery)
	if ecs.RegisterQueryPart(Door_Type.Id, querySource_Door_local_PositionQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Door_Type.Id, queryRow_Door_local_PositionQuery)
	if ecs.RegisterQueryPart(Tile_Type.Id, querySource_Tile_local_PositionQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Tile_Type.Id, queryRow_Tile_local_PositionQuery)
	if ecs.RegisterQueryPart(Unit_Type.Id, querySource_Unit_local_PositionQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Unit_Type.Id, queryRow_Unit_local_PositionQuery)

	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
