package demo

import (
	"ecs"
	"gone.test/demo/other"
)

type Squad struct {
	Members []ecs.Ref[DemoEntity]
}
type Trail struct {
	To       ecs.Ref[DemoEntity]
	Next     *Trail
	Repacked int
}

func (c *Trail) EcsRepackIds(fn func(ecs.Id) ecs.Id) {
	c.Repacked++
	if c.Next != nil {
		c.Next.To.Id = fn(c.Next.To.Id)
	}
}

type Roster struct {
	Things other.ThingRefs
	Pair   other.ThingPair
}
type Squaddie struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	S *Squad
	T *Trail
	R *Roster
}

var _SquaddieType = ecs.TypeId{
	Name:    "gone.test/demo.Squaddie",
	Version: 2,
}
var Squaddie_Type = &_SquaddieType
var _SquaddieDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Squaddie",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "S",
		Type:  "*Squad",
		Flags: 0,
	}, {
		Name:  "T",
		Type:  "*Trail",
		Flags: 0,
	}, {
		Name:  "R",
		Type:  "*Roster",
		Flags: 0,
	}},
	Components: []ecs.Access{{
		Component: "gone.test/demo.Squad",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.Trail",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.Roster",
		Write:     true,
		Part:      false,
	}},
	Hash:    "712a6bc1ff1a5b010d0376d222bbcffa",
	OldHash: "5f6c1d712f41ab6128fb02c7dcb9a468",
}

func (_gone_ecs_s *SquaddieStorage) EcsDesc() *ecs.TypeDesc {
	return _SquaddieDesc
}

func (_gone_ecs_e Squaddie) EcsFields() []any {
	return []any{_gone_ecs_e.S, _gone_ecs_e.T, _gone_ecs_e.R}
}

type SquaddieStorage struct {
	*ecs.BaseStorage
	world      ecs.WorldT
	compSquad  ecs.ComponentStorage[Squad]
	compTrail  ecs.ComponentStorage[Trail]
	compRoster ecs.ComponentStorage[Roster]
}

func NewSquaddieStorage() *SquaddieStorage {
	_gone_ecs_s := &SquaddieStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *SquaddieStorage) initBase() {
	if _SquaddieType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_SquaddieType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func SquaddieStorageIn(_gone_ecs_w ecs.WorldT) *SquaddieStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Squaddie_Type.Id).(*SquaddieStorage)
	return _gone_ecs_s
}

func SquaddieStorageInOrCreate(_gone_ecs_w ecs.WorldT) *SquaddieStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Squaddie_Type.Id).(*SquaddieStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewSquaddieStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *SquaddieStorage) TypeName() string {
	return _SquaddieType.Name
}

func (_gone_ecs_s *SquaddieStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *SquaddieStorage) Version() int {
	return _SquaddieDesc.Version
}

func (_gone_ecs_s *SquaddieStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *SquaddieStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *SquaddieStorage) Make(_gone_ecs_size ...int) Squaddie {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Squaddie.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Squaddie.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compSquad.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compTrail.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compRoster.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compSquad.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSquad.At(_gone_ecs_loc) = *new(Squad)
	_gone_ecs_s.compTrail.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compTrail.At(_gone_ecs_loc) = *new(Trail)
	_gone_ecs_s.compRoster.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compRoster.At(_gone_ecs_loc) = *new(Roster)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *SquaddieStorage) entityAt(_gone_ecs_id ecs.Id) Squaddie {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Squaddie{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		S: _gone_ecs_s.compSquad.At(_gone_ecs_loc),
		T: _gone_ecs_s.compTrail.At(_gone_ecs_loc),
		R: _gone_ecs_s.compRoster.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *SquaddieStorage) Enum() func(yield func(Squaddie) bool) {
	return func(_gone_ecs_yield func(Squaddie) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Squaddie{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					S: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					T: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
					R: ecs.PageItem(_gone_ecs_c2, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *SquaddieStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []Squad, _gone_ecs_c1 []Trail, _gone_ecs_c2 []Roster) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compSquad.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compTrail.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compRoster.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *SquaddieStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Squaddie) bool) {
	return func(_gone_ecs_yield func(Squaddie) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Squaddie{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					S: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					T: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
					R: ecs.PageItem(_gone_ecs_c2, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *SquaddieStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *SquaddieStorage) Each(_gone_ecs_fn func(Squaddie)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *SquaddieStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *SquaddieStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type SquaddieStorageI interface {
	AsSquaddie(id ecs.Id) (Squaddie, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Squaddie) Ref() ecs.Ref[Squaddie] {
	return ecs.MakeRef[Squaddie](_gone_ecs_e.Id)
}

func (_gone_ecs_e Squaddie) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Squaddie] {
	return ecs.MakeRef[Squaddie](_gone_ecs_id)
}

func (_gone_ecs_e Squaddie) Dispose() {
	ecs.MakeRef[Squaddie](_gone_ecs_e.Id).Dispose()
}

func (Squaddie) EcsLoad(_gone_ecs_id ecs.Id) (Squaddie, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *SquaddieStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Squaddie{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Squaddie{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			S: _gone_ecs_s.compSquad.At(_gone_ecs_loc),
			T: _gone_ecs_s.compTrail.At(_gone_ecs_loc),
			R: _gone_ecs_s.compRoster.At(_gone_ecs_loc),
		}, true
	case SquaddieStorageI:
		return _gone_ecs_s.AsSquaddie(_gone_ecs_id)
	}
	return Squaddie{}, false
}

func (Squaddie) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *SquaddieStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case SquaddieStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Squaddie) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(SquaddieStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *SquaddieStorage) AsSquaddie(_gone_ecs_id ecs.Id) (Squaddie, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *SquaddieStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *SquaddieStorage) load(_gone_ecs_id ecs.Id) (Squaddie, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Squaddie{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Squaddie{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		S: _gone_ecs_s.compSquad.At(_gone_ecs_loc),
		T: _gone_ecs_s.compTrail.At(_gone_ecs_loc),
		R: _gone_ecs_s.compRoster.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *SquaddieStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compSquad.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compTrail.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compRoster.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *SquaddieStorage) Free(_gone_ecs_e Squaddie) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *SquaddieStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compSquad, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compTrail, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compRoster, _gone_ecs_perm)
}

func (_gone_ecs_s *SquaddieStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *SquaddieStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compSquad.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compTrail.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compRoster.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *SquaddieStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compSquad.Clear()
	_gone_ecs_s.compTrail.Clear()
	_gone_ecs_s.compRoster.Clear()
}

func (_gone_ecs_e *Roster) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(ecs.Id) ecs.Id {
		return ecs.InvalidId
	})
}

func (_gone_ecs_e *Squad) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(ecs.Id) ecs.Id {
		return ecs.InvalidId
	})
}

func (_gone_ecs_e *Trail) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(ecs.Id) ecs.Id {
		return ecs.InvalidId
	})
}

func (_gone_ecs_e Squaddie) ClearSaveRefs() {
	if _gone_ecs_e.S != nil {
		_gone_ecs_e.S.ClearSaveRefs()
	}
	if _gone_ecs_e.T != nil {
		_gone_ecs_e.T.ClearSaveRefs()
	}
	if _gone_ecs_e.R != nil {
		_gone_ecs_e.R.ClearSaveRefs()
	}
}

func (_gone_ecs_s *SquaddieStorage) ClearSaveRefs() {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_e.ClearSaveRefs()
	}
}

func (_gone_ecs_c *Roster) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_i0 := range _gone_ecs_c.Things {
		_gone_ecs_c.Things[_gone_ecs_i0].Id = _gone_ecs_fn(_gone_ecs_c.Things[_gone_ecs_i0].Id)
	}
	_gone_ecs_c.Pair.A.Id = _gone_ecs_fn(_gone_ecs_c.Pair.A.Id)
	_gone_ecs_c.Pair.B.Id = _gone_ecs_fn(_gone_ecs_c.Pair.B.Id)
}

func (_gone_ecs_c *Roster) EcsCloneIds() {
	_gone_ecs_c.Things = ecs.CloneSlice(_gone_ecs_c.Things)
}

func (_gone_ecs_c *Squad) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_i0 := range _gone_ecs_c.Members {
		_gone_ecs_c.Members[_gone_ecs_i0].Id = _gone_ecs_fn(_gone_ecs_c.Members[_gone_ecs_i0].Id)
	}
}

func (_gone_ecs_c *Squad) EcsCloneIds() {
	_gone_ecs_c.Members = ecs.CloneSlice(_gone_ecs_c.Members)
}

func (_gone_ecs_c *Trail) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	_gone_ecs_c.To.Id = _gone_ecs_fn(_gone_ecs_c.To.Id)
}

func (_gone_ecs_c *Trail) EcsCloneIds() {}

func (_gone_ecs_s *SquaddieStorage) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_c := range _gone_ecs_s.compSquad.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
	for _gone_ecs_c := range _gone_ecs_s.compTrail.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
		_gone_ecs_c.EcsRepackIds(_gone_ecs_fn)
	}
	for _gone_ecs_c := range _gone_ecs_s.compRoster.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
}
