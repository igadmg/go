package demo

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"ecs"
	"goex/gobex"
)

// R5: a save whose world has a storage of a type the program no longer
// has. Without ecs.RegisterRemovedStorage it is not loaded, and nothing
// changes: a renamed type would lose its data silently. With it the
// section is skipped and the rest of the save loads.
func TestLoadSkipsRemovedType(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l := NewDemoWorld(), NewLinkWorld()
	a := d.DemoEntity.Make()
	a.SetGold(7)
	link := l.Linker.Make()
	link.Link.To = a.Ref()

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// The Linker section is renamed to a type that does not exist: as if
	// Linker had been removed from the program. The stream after the
	// header is the saved one.
	const removed = "gone.test/demo.RemovedEntity"
	r := bytes.NewReader(buf.Bytes())
	var header ecs.SaveHeader
	if err := gobex.NewDecoder(r).Decode(&header); err != nil {
		t.Fatalf("Decode header: %v", err)
	}
	rest := buf.Bytes()[len(buf.Bytes())-r.Len():]
	renamed := false
	for i := range header.Worlds {
		for j := range header.Worlds[i].Storages {
			if st := &header.Worlds[i].Storages[j]; st.Name == "gone.test/demo.Linker" {
				if len(st.Components) == 0 {
					t.Fatal("Linker saves no component: the skip would not cover one")
				}
				st.Name = removed
				renamed = true
			}
		}
	}
	if !renamed {
		t.Fatal("no Linker storage in the save")
	}
	var edited bytes.Buffer
	if err := gobex.NewEncoder(&edited).Encode(header); err != nil {
		t.Fatalf("Encode header: %v", err)
	}
	edited.Write(rest)
	save := edited.Bytes()

	before := d.DemoEntity.EntitiesCount()
	d.DemoEntity.Make()
	err := ecs.Load(gobex.NewDecoder(bytes.NewReader(save)), d, l)
	if !errors.Is(err, ecs.ErrInvalidSave) || !strings.Contains(err.Error(), "RegisterRemovedStorage") {
		t.Fatalf("Load without RegisterRemovedStorage = %v, want ErrInvalidSave naming RegisterRemovedStorage", err)
	}
	if n := d.DemoEntity.EntitiesCount(); n != before+1 {
		t.Fatalf("a rejected load changed the demo world: %d entities, want %d", n, before+1)
	}

	ecs.RegisterRemovedStorage(removed)
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(save)), d, l); err != nil {
		t.Fatalf("Load with the type removed: %v", err)
	}
	if n := d.DemoEntity.EntitiesCount(); n != before {
		t.Fatalf("demo world after load: %d entities, want %d", n, before)
	}
	for e := range d.DemoEntity.Enum() {
		if e.Gold() != 7 {
			t.Fatalf("loaded DemoEntity gold = %d, want 7", e.Gold())
		}
	}
	if n := l.Linker.EntitiesCount(); n != 0 {
		t.Fatalf("Linker after load: %d entities, want 0 (its section was dropped)", n)
	}
}
