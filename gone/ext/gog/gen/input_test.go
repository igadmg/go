package gen

import "testing"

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
