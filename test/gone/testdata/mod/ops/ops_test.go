//go:build gone

package ops

import (
	"strings"
	"testing"

	"gamemath/vector2"
)

func TestMoney(t *testing.T) {
	if Total != (Money{849}) {
		t.Errorf("Total = %v, want 849 (package initialization order)", Total)
	}
	a, b := Money{100}, Money{30}
	if got := a + b; got != (Money{130}) {
		t.Errorf("a + b = %v", got)
	}
	if got := a - b*2; got != (Money{40}) {
		t.Errorf("a - b*2 = %v", got)
	}
	if got := 3 * b; got != (Money{90}) {
		t.Errorf("3 * b = %v", got)
	}
	if got := -a; got != (Money{-100}) {
		t.Errorf("-a = %v", got)
	}
	if !(b < a) || a < b {
		t.Errorf("a < b is wrong")
	}
	if got := a.Half(); got != (Money{50}) {
		t.Errorf("a.Half() = %v", got)
	}

	m := a
	m += b
	m -= Money{10}
	m *= 2
	if m != (Money{240}) {
		t.Errorf("m = %v, want 240", m)
	}
	ms := map[string]Money{"x": a}
	ms["x"] += b
	if ms["x"] != (Money{130}) {
		t.Errorf("ms[x] = %v", ms["x"])
	}
	s := []Money{a}
	s[0] *= 3
	if s[0] != (Money{300}) {
		t.Errorf("s[0] = %v", s[0])
	}
}

// Operands are evaluated left to right in every form.
func TestEvaluationOrder(t *testing.T) {
	var log []string
	n := func(v int) int { log = append(log, "n"); return v }
	m := func(v Money) Money { log = append(log, "m"); return v }

	if got := n(2) * m(Money{5}); got != (Money{10}) {
		t.Errorf("right form = %v", got)
	}
	if got := m(Money{5}) * n(2); got != (Money{10}) {
		t.Errorf("left form = %v", got)
	}
	if got := strings.Join(log, ""); got != "nmmn" {
		t.Errorf("evaluation order %q, want %q", got, "nmmn")
	}
}

func TestVector2(t *testing.T) {
	pos := vector2.MakeFloat64(1, 2)
	vel := vector2.MakeFloat64(3, 4)
	if got := Step(pos, vel, 0.5); got != vector2.MakeFloat64(2.5, 4) {
		t.Errorf("Step = %v", got)
	}

	checks := []struct {
		name      string
		got, want vector2.Float64
	}{
		{"pos + vel*2", pos + vel*2, vector2.MakeFloat64(7, 10)},
		{"2 * vel", 2 * vel, vector2.MakeFloat64(6, 8)},
		{"2.5 * vel", 2.5 * vel, vector2.MakeFloat64(7.5, 10)},
		{"-pos", -pos, vector2.MakeFloat64(-1, -2)},
		{"vel - pos", vel - pos, vector2.MakeFloat64(2, 2)},
		{"vel * vel", vel * vel, vector2.MakeFloat64(9, 16)},
		{"vel / vel", vel / vel, vector2.MakeFloat64(1, 1)},
		{"vel / 2.0", vel / 2.0, vector2.MakeFloat64(1.5, 2)},
		{"Mid", Mid(pos, vel), vector2.MakeFloat64(2, 3)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}

	var f32 float32 = 2
	if got := vel * f32; got != vector2.MakeFloat64(6, 8) {
		t.Errorf("vel * f32 = %v", got)
	}

	q := pos
	q += vel
	q *= 3
	q /= 3.0
	if q != vector2.MakeFloat64(4, 6) {
		t.Errorf("q = %v", q)
	}

	vi := vector2.MakeInt(1, 2)
	if got := vi + vi*3; got != vector2.MakeInt(4, 8) {
		t.Errorf("vi + vi*3 = %v", got)
	}
	if got := Mid(vi, vector2.MakeInt(3, 6)); got != vector2.MakeInt(2, 4) {
		t.Errorf("Mid(int) = %v", got)
	}
}
