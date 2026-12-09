package demo

import (
	"fmt"
	"slices"
	"testing"
)

func TestEnumString(t *testing.T) {
	for _, tc := range []struct {
		v    fmt.Stringer
		want string
	}{
		{GoodsFood, "Food"},
		{GoodsSugar, "Sugar"},
		{GoodsOre, "Ore"},      // GoodsLast has the same value: the first name wins
		{Goods(2), "Goods(2)"}, // the blank constant has no name
		{Goods(255), "Goods(255)"},
		{FlagA, "A"},
		{FlagL, "L"},
		{FlagA | FlagB, "Flags(3)"},
		{Freezing, "freezing"},
		{Hot, "hot"},
		{Temperature(-128), "Temperature(-128)"},
		{Temperature(127), "Temperature(127)"},
		{Winter, "Winter"},
		{Summer, "Summer"},
		{Season(-2), "Season(-2)"},
		{Season(2), "Season(2)"},
	} {
		if got := tc.v.String(); got != tc.want {
			t.Errorf("%T(%v).String() = %q, want %q", tc.v, tc.v, got, tc.want)
		}
	}
	if got := fmt.Sprint(GoodsSugar); got != "Sugar" {
		t.Errorf("fmt.Sprint(GoodsSugar) = %q", got)
	}
}

func TestEnumParse(t *testing.T) {
	if g, err := ParseGoods("Sugar"); err != nil || g != GoodsSugar {
		t.Errorf("ParseGoods(Sugar) = %v, %v", g, err)
	}
	if g, err := ParseGoods("Last"); err != nil || g != GoodsLast {
		t.Errorf("ParseGoods(Last) = %v, %v; an alias parses too", g, err)
	}
	g := GoodsOre
	if err := g.Parse("Bogus"); err == nil || g != 0 {
		t.Errorf("Parse(Bogus) = %v, value %v; want an error and the zero value", err, g)
	} else if want := `invalid Goods value: "Bogus"`; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	if f, err := ParseFlags("K"); err != nil || f != FlagK {
		t.Errorf("ParseFlags(K) = %v, %v", f, err)
	}
	if v, err := ParseTemperature("freezing"); err != nil || v != Freezing {
		t.Errorf("ParseTemperature(freezing) = %v, %v", v, err)
	}
	for _, v := range SeasonValues() {
		if p, err := ParseSeason(v.String()); err != nil || p != v {
			t.Errorf("ParseSeason(%q) = %v, %v", v, p, err)
		}
	}
}

func TestEnumValues(t *testing.T) {
	if got, want := GoodsValues(), []Goods{GoodsFood, GoodsSugar, GoodsOre}; !slices.Equal(got, want) {
		t.Errorf("GoodsValues() = %v, want %v", got, want)
	}
	vs := GoodsValues()
	vs[0] = GoodsOre
	if GoodsValues()[0] != GoodsFood {
		t.Error("GoodsValues returns the table itself, not a copy")
	}
	if got := len(FlagsValues()); got != 12 {
		t.Errorf("len(FlagsValues()) = %d, want 12", got)
	}
	if got, want := TemperatureValues(), []Temperature{Freezing, Mild, Hot}; !slices.Equal(got, want) {
		t.Errorf("TemperatureValues() = %v, want %v", got, want)
	}
	for _, tc := range []struct {
		ok   bool
		want bool
	}{
		{GoodsOre.IsValid(), true},
		{Goods(2).IsValid(), false},
		{FlagC.IsValid(), true},
		{(FlagA | FlagC).IsValid(), false},
		{Mild.IsValid(), true},
		{Temperature(1).IsValid(), false},
		{Winter.IsValid(), true},
		{Season(3).IsValid(), false},
	} {
		if tc.ok != tc.want {
			t.Errorf("IsValid = %v, want %v", tc.ok, tc.want)
		}
	}
}

func TestEnumYAML(t *testing.T) {
	// go.yaml calls MarshalYAML and the UnmarshalYAML form with a construct
	// function; this is what it does with them.
	v, err := GoodsOre.MarshalYAML()
	if err != nil || v != "Ore" {
		t.Errorf("MarshalYAML() = %v, %v", v, err)
	}
	var g Goods
	err = g.UnmarshalYAML(func(out any) error {
		*out.(*string) = "Sugar"
		return nil
	})
	if err != nil || g != GoodsSugar {
		t.Errorf("UnmarshalYAML(Sugar) = %v, value %v", err, g)
	}
	if err := g.UnmarshalYAML(func(out any) error {
		*out.(*string) = "Bogus"
		return nil
	}); err == nil {
		t.Error("UnmarshalYAML(Bogus) = nil error")
	}
}
