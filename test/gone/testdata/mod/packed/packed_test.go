package packed

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestWordSize(t *testing.T) {
	if n := unsafe.Sizeof(Packed{}); n != 2 {
		t.Errorf("sizeof(Packed) = %d, want 2", n)
	}
	if n := unsafe.Sizeof(Small{}); n != 1 {
		t.Errorf("sizeof(Small) = %d, want 1", n)
	}
	if n := unsafe.Sizeof(Signed{}); n != 8 {
		t.Errorf("sizeof(Signed) = %d, want 8", n)
	}
}

func TestPacked(t *testing.T) {
	p := Packed{}.SetA(15).SetB(4095)
	if p.GetA() != 15 || p.GetB() != 4095 || p.Value != 0xFFFF {
		t.Errorf("A, B, Value = %d, %d, %#x; want 15, 4095, 0xffff", p.GetA(), p.GetB(), p.Value)
	}
	p = p.SetA(3)
	if p.GetA() != 3 || p.GetB() != 4095 || p.Value != 0x3FFF {
		t.Errorf("after SetA(3): A, B, Value = %d, %d, %#x", p.GetA(), p.GetB(), p.Value)
	}
	s := Small{}.SetOn(true).SetN(127)
	if !s.GetOn() || s.GetN() != 127 || s.Value != 0xFF {
		t.Errorf("Small = %v, %d, %#x", s.GetOn(), s.GetN(), s.Value)
	}
}

func TestSigned(t *testing.T) {
	for _, v := range []int8{-16, -3, -1, 0, 1, 15} {
		if got := (Signed{}).SetDelta(v).GetDelta(); got != v {
			t.Errorf("Delta %d read back as %d", v, got)
		}
	}
	for _, v := range []time.Duration{-32768, -3, 0, 3, 32767} {
		if got := (Signed{}).SetD(v).GetD(); got != v {
			t.Errorf("D %v read back as %v", v, got)
		}
	}
	for _, v := range []Level{-4, -1, 0, 3} {
		if got := (Signed{}).SetL(v).GetL(); got != v {
			t.Errorf("L %d read back as %d", v, got)
		}
	}
	// Fields do not leak into each other.
	s := Signed{}.SetDelta(-1).SetD(-1).SetL(-1)
	s = s.SetD(5)
	if s.GetDelta() != -1 || s.GetD() != 5 || s.GetL() != -1 {
		t.Errorf("Delta, D, L = %d, %v, %d; want -1, 5ns, -1", s.GetDelta(), s.GetD(), s.GetL())
	}
	// Truncation keeps the low bits, as C bit fields do: 17 in 5 bits is -15.
	if got := (Signed{}).SetDelta(17).GetDelta(); got != -15 {
		t.Errorf("Delta 17 read back as %d, want -15", got)
	}
}

// An imported field type that is not an integer type is rejected after the
// type check: the accessors would compile and silently drop the fraction.
func TestImportedFloatRejected(t *testing.T) {
	gobin := filepath.Join(runtime.GOROOT(), "bin", "go")
	for _, tc := range []struct {
		field string
		want  string
	}{
		{"X f.F : 32", "GONE bits X: field X: floating-point type example.test/f.F cannot be a bit field"},
		{"X f.U : 12", "GONE bits X: field X: 12 bits do not fit in example.test/f.U"},
		{"X f.P : 12", "GONE bits X: field X: platform-sized type example.test/f.P cannot be a bit field"},
	} {
		dir := t.TempDir()
		write := func(name, src string) {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		write("go.mod", "module example.test\n\ngo 1.26\n")
		write("f/f.go", "package f\n\ntype F float32\ntype U uint8\ntype P uintptr\n")
		write("p/p.gone", "package p\n\nimport \"example.test/f\"\n\ntype X bits {\n\t"+tc.field+"\n\t_ uint64\n}\n")
		cmd := exec.Command(gobin, "build", "./p")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Errorf("%s: build succeeded, want an error", tc.field)
			continue
		}
		if !strings.Contains(string(out), tc.want) {
			t.Errorf("%s: output does not contain %q:\n%s", tc.field, tc.want, out)
		}
		if !strings.Contains(string(out), "p.gone:6") {
			t.Errorf("%s: error is not at the field (p.gone:6):\n%s", tc.field, out)
		}
	}
}
