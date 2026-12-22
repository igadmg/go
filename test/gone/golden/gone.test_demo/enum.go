package demo

type Goods uint8

const (
	GoodsFood Goods = iota
	GoodsSugar
	_
	GoodsOre
	GoodsLast = GoodsOre
)

type Flags int

const (
	FlagA Flags = 1 << iota
	FlagB
	FlagC
	FlagD
	FlagE
	FlagF
	FlagG
	FlagH
	FlagI
	FlagJ
	FlagK
	FlagL
)

type Temperature int8

const (
	Freezing Temperature = -100
	Mild     Temperature = 0
	Hot      Temperature = 100
)

type Season int8

const (
	Winter Season = iota - 1
	Spring
	Summer
)

type _gone_enum_int interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}
type _gone_enum_table[T _gone_enum_int] struct {
	typ    string
	values []T
	names  []string
	min    T
	dense  []int32
	sparse map[T]int32
	byName map[string]T
}

func _gone_enum_make[_gone_enum_T _gone_enum_int](_gone_enum_typ string, _gone_enum_values []_gone_enum_T, _gone_enum_names []string) *_gone_enum_table[_gone_enum_T] {
	_gone_enum_t := &_gone_enum_table[_gone_enum_T]{
		typ:    _gone_enum_typ,
		byName: make(map[string]_gone_enum_T, len(_gone_enum_names)),
	}
	_gone_enum_seen := make(map[_gone_enum_T]bool, len(_gone_enum_values))
	for _gone_enum_i, _gone_enum_v := range _gone_enum_values {
		_gone_enum_t.byName[_gone_enum_names[_gone_enum_i]] = _gone_enum_v
		if _gone_enum_seen[_gone_enum_v] {
			continue
		}
		_gone_enum_seen[_gone_enum_v] = true
		_gone_enum_t.values = append(_gone_enum_t.values, _gone_enum_v)
		_gone_enum_t.names = append(_gone_enum_t.names, _gone_enum_names[_gone_enum_i])
	}
	if len(_gone_enum_t.values) == 0 {
		return _gone_enum_t
	}
	_gone_enum_lo, _gone_enum_hi := _gone_enum_t.values[0], _gone_enum_t.values[0]
	for _, _gone_enum_v := range _gone_enum_t.values {
		if _gone_enum_v < _gone_enum_lo {
			_gone_enum_lo = _gone_enum_v
		}
		if _gone_enum_v > _gone_enum_hi {
			_gone_enum_hi = _gone_enum_v
		}
	}
	_gone_enum_t.min = _gone_enum_lo
	if _gone_enum_span := uint64(_gone_enum_hi - _gone_enum_lo); _gone_enum_span < uint64(2*len(_gone_enum_t.values)+8) {
		_gone_enum_t.dense = make([]int32, _gone_enum_span+1)
		for _gone_enum_i, _gone_enum_v := range _gone_enum_t.values {
			_gone_enum_t.dense[uint64(_gone_enum_v-_gone_enum_lo)] = int32(_gone_enum_i + 1)
		}
		return _gone_enum_t
	}
	_gone_enum_t.sparse = make(map[_gone_enum_T]int32, len(_gone_enum_t.values))
	for _gone_enum_i, _gone_enum_v := range _gone_enum_t.values {
		_gone_enum_t.sparse[_gone_enum_v] = int32(_gone_enum_i + 1)
	}
	return _gone_enum_t
}

func (_gone_enum_t *_gone_enum_table[_gone_enum_T]) index(_gone_enum_v _gone_enum_T) int {
	if _gone_enum_t.dense != nil {
		if _gone_enum_v >= _gone_enum_t.min {
			if _gone_enum_d := uint64(_gone_enum_v - _gone_enum_t.min); _gone_enum_d < uint64(len(_gone_enum_t.dense)) {
				return int(_gone_enum_t.dense[_gone_enum_d]) - 1
			}
		}
		return -1
	}
	if _gone_enum_i, _gone_enum_ok := _gone_enum_t.sparse[_gone_enum_v]; _gone_enum_ok {
		return int(_gone_enum_i) - 1
	}
	return -1
}

func (_gone_enum_t *_gone_enum_table[_gone_enum_T]) name(_gone_enum_v _gone_enum_T) string {
	if _gone_enum_i := _gone_enum_t.index(_gone_enum_v); _gone_enum_i >= 0 {
		return _gone_enum_t.names[_gone_enum_i]
	}
	return _gone_enum_t.typ + "(" + _gone_enum_itoa(_gone_enum_v) + ")"
}

func (_gone_enum_t *_gone_enum_table[_gone_enum_T]) parse(_gone_enum_s string) (_gone_enum_T, error) {
	if _gone_enum_v, _gone_enum_ok := _gone_enum_t.byName[_gone_enum_s]; _gone_enum_ok {
		return _gone_enum_v, nil
	}
	var _gone_enum_zero _gone_enum_T
	return _gone_enum_zero, &_gone_enum_error{
		typ:   _gone_enum_t.typ,
		value: _gone_enum_s,
	}
}

func _gone_enum_itoa[_gone_enum_T _gone_enum_int](_gone_enum_v _gone_enum_T) string {
	var _gone_enum_u uint64
	_gone_enum_neg := _gone_enum_v < 0
	if _gone_enum_neg {
		_gone_enum_u = uint64(-(_gone_enum_v + 1)) + 1
	} else {
		_gone_enum_u = uint64(_gone_enum_v)
	}
	var _gone_enum_b [21]byte
	_gone_enum_i := len(_gone_enum_b)
	for {
		_gone_enum_i--
		_gone_enum_b[_gone_enum_i] = byte('0' + _gone_enum_u%10)
		_gone_enum_u /= 10
		if _gone_enum_u == 0 {
			break
		}
	}
	if _gone_enum_neg {
		_gone_enum_i--
		_gone_enum_b[_gone_enum_i] = '-'
	}
	return string(_gone_enum_b[_gone_enum_i:])
}

type _gone_enum_error struct {
	typ   string
	value string
}

func (_gone_enum_e *_gone_enum_error) Error() string {
	return "invalid " + _gone_enum_e.typ + " value: \"" + _gone_enum_e.value + "\""
}

func _gone_enum_new_Flags() *_gone_enum_table[Flags] {
	return _gone_enum_make[Flags]("Flags", []Flags{FlagA, FlagB, FlagC, FlagD, FlagE, FlagF, FlagG, FlagH, FlagI, FlagJ, FlagK, FlagL}, []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L"})
}

var _gone_enum_Flags = _gone_enum_new_Flags()

func _gone_enum_table_Flags() *_gone_enum_table[Flags] {
	if _gone_enum_t := _gone_enum_Flags; _gone_enum_t != nil {
		return _gone_enum_t
	}
	return _gone_enum_new_Flags()
}

func (_gone_enum_v Flags) String() string {
	return _gone_enum_table_Flags().name(_gone_enum_v)
}

func ParseFlags(_gone_enum_s string) (Flags, error) {
	return _gone_enum_table_Flags().parse(_gone_enum_s)
}

func (_gone_enum_v *Flags) Parse(_gone_enum_s string) error {
	_gone_enum_p, _gone_enum_err := _gone_enum_table_Flags().parse(_gone_enum_s)
	*_gone_enum_v = _gone_enum_p
	return _gone_enum_err
}

func FlagsValues() []Flags {
	return append([]Flags(nil), _gone_enum_table_Flags().values...)
}

func (_gone_enum_v Flags) IsValid() bool {
	return _gone_enum_table_Flags().index(_gone_enum_v) >= 0
}

func _gone_enum_new_Goods() *_gone_enum_table[Goods] {
	return _gone_enum_make[Goods]("Goods", []Goods{GoodsFood, GoodsSugar, GoodsOre, GoodsLast}, []string{"Food", "Sugar", "Ore", "Last"})
}

var _gone_enum_Goods = _gone_enum_new_Goods()

func _gone_enum_table_Goods() *_gone_enum_table[Goods] {
	if _gone_enum_t := _gone_enum_Goods; _gone_enum_t != nil {
		return _gone_enum_t
	}
	return _gone_enum_new_Goods()
}

func (_gone_enum_v Goods) String() string {
	return _gone_enum_table_Goods().name(_gone_enum_v)
}

func ParseGoods(_gone_enum_s string) (Goods, error) {
	return _gone_enum_table_Goods().parse(_gone_enum_s)
}

func (_gone_enum_v *Goods) Parse(_gone_enum_s string) error {
	_gone_enum_p, _gone_enum_err := _gone_enum_table_Goods().parse(_gone_enum_s)
	*_gone_enum_v = _gone_enum_p
	return _gone_enum_err
}

func GoodsValues() []Goods {
	return append([]Goods(nil), _gone_enum_table_Goods().values...)
}

func (_gone_enum_v Goods) IsValid() bool {
	return _gone_enum_table_Goods().index(_gone_enum_v) >= 0
}

func (_gone_enum_v Goods) MarshalYAML() (any, error) {
	return _gone_enum_v.String(), nil
}

func (_gone_enum_v *Goods) UnmarshalYAML(_gone_enum_construct func(any) error) error {
	var _gone_enum_s string
	if _gone_enum_err := _gone_enum_construct(&_gone_enum_s); _gone_enum_err != nil {
		return _gone_enum_err
	}
	return _gone_enum_v.Parse(_gone_enum_s)
}

func _gone_enum_new_Season() *_gone_enum_table[Season] {
	return _gone_enum_make[Season]("Season", []Season{Winter, Spring, Summer}, []string{"Winter", "Spring", "Summer"})
}

var _gone_enum_Season = _gone_enum_new_Season()

func _gone_enum_table_Season() *_gone_enum_table[Season] {
	if _gone_enum_t := _gone_enum_Season; _gone_enum_t != nil {
		return _gone_enum_t
	}
	return _gone_enum_new_Season()
}

func (_gone_enum_v Season) String() string {
	return _gone_enum_table_Season().name(_gone_enum_v)
}

func ParseSeason(_gone_enum_s string) (Season, error) {
	return _gone_enum_table_Season().parse(_gone_enum_s)
}

func (_gone_enum_v *Season) Parse(_gone_enum_s string) error {
	_gone_enum_p, _gone_enum_err := _gone_enum_table_Season().parse(_gone_enum_s)
	*_gone_enum_v = _gone_enum_p
	return _gone_enum_err
}

func SeasonValues() []Season {
	return append([]Season(nil), _gone_enum_table_Season().values...)
}

func (_gone_enum_v Season) IsValid() bool {
	return _gone_enum_table_Season().index(_gone_enum_v) >= 0
}

func _gone_enum_new_Temperature() *_gone_enum_table[Temperature] {
	return _gone_enum_make[Temperature]("Temperature", []Temperature{Freezing, Mild, Hot}, []string{"freezing", "mild", "hot"})
}

var _gone_enum_Temperature = _gone_enum_new_Temperature()

func _gone_enum_table_Temperature() *_gone_enum_table[Temperature] {
	if _gone_enum_t := _gone_enum_Temperature; _gone_enum_t != nil {
		return _gone_enum_t
	}
	return _gone_enum_new_Temperature()
}

func (_gone_enum_v Temperature) String() string {
	return _gone_enum_table_Temperature().name(_gone_enum_v)
}

func ParseTemperature(_gone_enum_s string) (Temperature, error) {
	return _gone_enum_table_Temperature().parse(_gone_enum_s)
}

func (_gone_enum_v *Temperature) Parse(_gone_enum_s string) error {
	_gone_enum_p, _gone_enum_err := _gone_enum_table_Temperature().parse(_gone_enum_s)
	*_gone_enum_v = _gone_enum_p
	return _gone_enum_err
}

func TemperatureValues() []Temperature {
	return append([]Temperature(nil), _gone_enum_table_Temperature().values...)
}

func (_gone_enum_v Temperature) IsValid() bool {
	return _gone_enum_table_Temperature().index(_gone_enum_v) >= 0
}
