package enuminit

import "testing"

func TestEnumBeforeInit(t *testing.T) {
	if early != "Sugar" || earlyUnknown != "Goods(200)" || !earlyValid {
		t.Errorf("at package level: %q, %q, %v; want Sugar, Goods(200), true", early, earlyUnknown, earlyValid)
	}
	if v, err := ParseGoods("Sugar"); err != nil || v != Sugar || len(GoodsValues()) != 2 {
		t.Errorf("ParseGoods = %v, %v; values %v", v, err, GoodsValues())
	}
}
