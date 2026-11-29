package lazy_test

import (
	"testing"

	"lazy"
)

func TestLazyOfString(t *testing.T) {
	const sample = "x"

	called := 0

	data := lazy.OfFn[string]{
		New: func(...any) string { called++; return sample },
	}

	if called != 0 {
		t.Fatal("failed 1")
	}

	if data.Value() != sample {
		t.Fatal("failed 2")
	}

	if called != 1 {
		t.Fatal("failed 3")
	}

	if data.Value() != sample {
		t.Fatal("failed 4")
	}

	if called != 1 {
		t.Fatal("failed 5")
	}

	data2 := lazy.NewFn(func() string { return sample })
	if data2.Value() != sample {
		t.Fatal("failed 6")
	}
	// println( data2.Value())
}

func BenchmarkValue(b *testing.B) {
	data := lazy.OfFn[string]{
		New: func(...any) string { return "lazy string" },
	}

	var res string
	for i := 0; i < b.N; i++ {
		res = data.Value()
	}

	if res != "lazy string" {
		b.Fatal("bad string")
	}
}
