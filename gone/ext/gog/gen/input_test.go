package gen

import (
	"go/types"
	"strings"
	"testing"
)

func TestParseInput(t *testing.T) {
	raw := `{
	click: {
		desktop: {
			KeyInputEntity: {
				keyfn: 's.InputClickKey()',
			}
		},
		laptop: desktop,
		default: desktop
	}
}`
	spec, err := parseInput(raw)
	if err != nil {
		t.Fatalf("parseInput: %v", err)
	}
	if len(spec.Schemes) != 3 {
		t.Fatalf("schemes = %+v", spec.Schemes)
	}
	d := spec.Schemes["desktop"]
	if d == nil || len(d.Items) != 1 {
		t.Fatalf("desktop = %+v", d)
	}
	if d.Items[0].Name != "click" || d.Items[0].Kind != "KeyInputEntity" || d.Items[0].Props["keyfn"] != "s.InputClickKey()" {
		t.Fatalf("item = %+v", d.Items[0])
	}
	if spec.Schemes["laptop"] == nil || len(spec.Schemes["laptop"].Items) != 1 {
		t.Fatalf("laptop alias = %+v", spec.Schemes["laptop"])
	}
}

// An empty scheme exists as a type with no Item fields and an empty Build:
// it is not dropped and does not fall back to default.
func TestParseInputEmptyScheme(t *testing.T) {
	raw := `{
	click: {
		desktop: {},
		laptop: {
			KeyInputEntity: {
				keyfn: 's.InputClickKey()',
			}
		},
		default: desktop
	}
}`
	spec, err := parseInput(raw)
	if err != nil {
		t.Fatalf("parseInput: %v", err)
	}
	d := spec.Schemes["desktop"]
	if d == nil || len(d.Items) != 0 {
		t.Fatalf("desktop = %+v, want an empty scheme", d)
	}
	if got := spec.Schemes["laptop"]; got == nil || len(got.Items) != 1 {
		t.Fatalf("laptop = %+v, want one item", got)
	}

	var b strings.Builder
	p := newPrinter(types.NewPackage("example.com/p", "p"))
	if err := generateInputScheme(p, &b, &entity{name: "S"}, d, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "goginput.Item") {
		t.Fatalf("empty scheme declares item fields:\n%s", b.String())
	}
	if strings.Contains(b.String(), "s := o.Screen()") {
		t.Fatalf("empty scheme declares a screen:\n%s", b.String())
	}
}
