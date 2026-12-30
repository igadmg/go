package demo

import c "ecs"

type loc struct {
	X int
}
type Shadowed struct {
	At    loc
	ByRef map[c.Ref[DemoEntity]]int
	To    c.Ref[DemoEntity]
}
type ShadowEntity struct {
	c.MetaTag `ecs:"archetype"`
	c.Archetype
	S *Shadowed
}

var _ShadowEntityType = c.TypeId{
	Name:    "gone.test/demo.ShadowEntity",
	Version: 1,
}
var ShadowEntity_Type = &_ShadowEntityType
var _ShadowEntityDesc = &c.TypeDesc{
	Name:    "gone.test/demo.ShadowEntity",
	Kind:    c.KindArchetype,
	Version: 1,
	Fields: []c.FieldDesc{{
		Name:  "S",
		Type:  "*Shadowed",
		Flags: 0,
	}},
	Components: []c.Access{{
		Component: "gone.test/demo.Shadowed",
		Write:     true,
		Part:      false,
	}},
	Hash:    "7d4cdecf1e1228f92501c06a426ff680",
	OldHash: "489fb08744277ca66ff6e3b82f155653",
}

func (_gone_ecs_s *ShadowEntityStorage) EcsDesc() *c.TypeDesc {
	return _ShadowEntityDesc
}

func (_gone_ecs_e ShadowEntity) EcsFields() []any {
	return []any{_gone_ecs_e.S}
}

type ShadowEntityStorage struct {
	*c.BaseStorage
	world        c.WorldT
	compShadowed c.ComponentStorage[Shadowed]
}

func NewShadowEntityStorage() *ShadowEntityStorage {
	_gone_ecs_s := &ShadowEntityStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *ShadowEntityStorage) initBase() {
	if _ShadowEntityType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := c.MakeBaseStorageWorld(_ShadowEntityType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func ShadowEntityStorageIn(_gone_ecs_w c.WorldT) *ShadowEntityStorage {
	_gone_ecs_s, _ := c.StorageFor(_gone_ecs_w, ShadowEntity_Type.Id).(*ShadowEntityStorage)
	return _gone_ecs_s
}

func ShadowEntityStorageInOrCreate(_gone_ecs_w c.WorldT) *ShadowEntityStorage {
	if _gone_ecs_s, _gone_ecs_ok := c.StorageFor(_gone_ecs_w, ShadowEntity_Type.Id).(*ShadowEntityStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewShadowEntityStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *ShadowEntityStorage) TypeName() string {
	return _ShadowEntityType.Name
}

func (_gone_ecs_s *ShadowEntityStorage) SetWorld(_gone_ecs_world c.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		c.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	c.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *ShadowEntityStorage) Version() int {
	return _ShadowEntityDesc.Version
}

func (_gone_ecs_s *ShadowEntityStorage) EcsSaveStorage() c.SaveStorage {
	return c.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *ShadowEntityStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *ShadowEntityStorage) Make(_gone_ecs_size ...int) ShadowEntity {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: ShadowEntity.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: ShadowEntity.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compShadowed.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compShadowed.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compShadowed.At(_gone_ecs_loc) = *new(Shadowed)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *ShadowEntityStorage) entityAt(_gone_ecs_id c.Id) ShadowEntity {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return ShadowEntity{
		Archetype: c.Archetype{
			Id: _gone_ecs_id,
		},
		S: _gone_ecs_s.compShadowed.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *ShadowEntityStorage) Enum() func(yield func(ShadowEntity) bool) {
	return func(_gone_ecs_yield func(ShadowEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(ShadowEntity{
					Archetype: c.Archetype{
						Id: _gone_ecs_id,
					},
					S: c.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ShadowEntityStorage) pagesAt(_gone_ecs_l c.Loc) (_gone_ecs_n int, _gone_ecs_c0 []Shadowed) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compShadowed.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *ShadowEntityStorage) EnumPart(_gone_ecs_part c.Part) func(yield func(ShadowEntity) bool) {
	return func(_gone_ecs_yield func(ShadowEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(ShadowEntity{
					Archetype: c.Archetype{
						Id: _gone_ecs_id,
					},
					S: c.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ShadowEntityStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *ShadowEntityStorage) Each(_gone_ecs_fn func(ShadowEntity)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *ShadowEntityStorage) EcsItems() func(yield func(c.Id, any) bool) {
	return func(_gone_ecs_yield func(c.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *ShadowEntityStorage) EcsItem(_gone_ecs_id c.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type ShadowEntityStorageI interface {
	AsShadowEntity(id c.Id) (ShadowEntity, bool)
	ReleaseId(id c.Id) bool
}

func (_gone_ecs_e ShadowEntity) Ref() c.Ref[ShadowEntity] {
	return c.MakeRef[ShadowEntity](_gone_ecs_e.Id)
}

func (_gone_ecs_e ShadowEntity) RefFromId(_gone_ecs_id c.Id) c.Ref[ShadowEntity] {
	return c.MakeRef[ShadowEntity](_gone_ecs_id)
}

func (_gone_ecs_e ShadowEntity) Dispose() {
	c.MakeRef[ShadowEntity](_gone_ecs_e.Id).Dispose()
}

func (ShadowEntity) EcsLoad(_gone_ecs_id c.Id) (ShadowEntity, bool) {
	switch _gone_ecs_s := c.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ShadowEntityStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return ShadowEntity{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return ShadowEntity{
			Archetype: c.Archetype{
				Id: _gone_ecs_id,
			},
			S: _gone_ecs_s.compShadowed.At(_gone_ecs_loc),
		}, true
	case ShadowEntityStorageI:
		return _gone_ecs_s.AsShadowEntity(_gone_ecs_id)
	}
	return ShadowEntity{}, false
}

func (ShadowEntity) EcsRelease(_gone_ecs_id c.Id) bool {
	switch _gone_ecs_s := c.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ShadowEntityStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case ShadowEntityStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (ShadowEntity) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(ShadowEntityStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *ShadowEntityStorage) AsShadowEntity(_gone_ecs_id c.Id) (ShadowEntity, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *ShadowEntityStorage) ReleaseId(_gone_ecs_id c.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *ShadowEntityStorage) load(_gone_ecs_id c.Id) (ShadowEntity, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return ShadowEntity{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return ShadowEntity{
		Archetype: c.Archetype{
			Id: _gone_ecs_id,
		},
		S: _gone_ecs_s.compShadowed.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *ShadowEntityStorage) release(_gone_ecs_id c.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compShadowed.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *ShadowEntityStorage) Free(_gone_ecs_e ShadowEntity) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *ShadowEntityStorage) EcsCompact(_gone_ecs_perm []int) {
	c.CompactColumn(&_gone_ecs_s.compShadowed, _gone_ecs_perm)
}

func (_gone_ecs_s *ShadowEntityStorage) SaveFiltered(_gone_ecs_w c.Encoder, _gone_ecs_filter *c.SaveFilter) error {
	_gone_ecs_ids := make([]c.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]c.Id, len(_gone_ecs_ids))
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

func (_gone_ecs_s *ShadowEntityStorage) EcsLoadPrepareNamed(_gone_ecs_w c.Decoder, _gone_ecs_remap *c.IdRemap, _gone_ecs_saved c.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []c.Id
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
			if _gone_ecs_err := c.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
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
			_gone_ecs_s.compShadowed.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *ShadowEntityStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compShadowed.Clear()
}

func (_gone_ecs_e *Shadowed) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(c.Id) c.Id {
		return c.InvalidId
	})
}

func (_gone_ecs_e ShadowEntity) ClearSaveRefs() {
	if _gone_ecs_e.S != nil {
		_gone_ecs_e.S.ClearSaveRefs()
	}
}

func (_gone_ecs_s *ShadowEntityStorage) ClearSaveRefs() {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_e.ClearSaveRefs()
	}
}

func (_gone_ecs_c *Shadowed) EcsRemapIds(_gone_ecs_fn func(c.Id) c.Id) {
	if len(_gone_ecs_c.ByRef) > 0 {
		_gone_ecs_m0 := make(map[c.Ref[DemoEntity]]int, len(_gone_ecs_c.ByRef))
		for _gone_ecs_k0, _gone_ecs_v0 := range _gone_ecs_c.ByRef {
			var _gone_ecs_ok bool
			if _gone_ecs_k0.Id, _gone_ecs_ok = c.RemapKey(_gone_ecs_k0.Id, _gone_ecs_fn); !_gone_ecs_ok {
				continue
			}
			_gone_ecs_m0[_gone_ecs_k0] = _gone_ecs_v0
		}
		_gone_ecs_c.ByRef = _gone_ecs_m0
	}
	_gone_ecs_c.To.Id = _gone_ecs_fn(_gone_ecs_c.To.Id)
}

func (_gone_ecs_c *Shadowed) EcsCloneIds() {
	if _gone_ecs_c.ByRef != nil {
		_gone_ecs_m0 := make(map[c.Ref[DemoEntity]]int, len(_gone_ecs_c.ByRef))
		for _gone_ecs_k0, _gone_ecs_v0 := range _gone_ecs_c.ByRef {
			_gone_ecs_m0[_gone_ecs_k0] = _gone_ecs_v0
		}
		_gone_ecs_c.ByRef = _gone_ecs_m0
	}
}

func (_gone_ecs_s *ShadowEntityStorage) EcsRemapIds(_gone_ecs_fn func(c.Id) c.Id) {
	for _gone_ecs_c := range _gone_ecs_s.compShadowed.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
}
