package demo

import (
	"bytes"
	"errors"
	"testing"

	"ecs"
	"goex/gobex"
)

// A save is packed: live entities are renumbered without holes, refs follow
// them, and a ref to a freed entity is saved as InvalidId. Before packing, a
// freed slot came back from a load with generation 0, so the first Make
// after the load revived stale refs to it.
func TestSavePacksIdsAndRefs(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	dead := d.DemoEntity.Make()
	alive := d.DemoEntity.Make()
	alive.Data.Gold = 7
	l := NewLinkWorld()
	toDead := l.Linker.Make()
	toDead.Link.To = dead.Ref()
	toAlive := l.Linker.Make()
	toAlive.Link.To = alive.Ref()
	if !d.DemoEntity.Free(dead) {
		t.Fatal("Free failed")
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// Save packs the live worlds in place (D60): the entity left is number
	// 1 and the refs follow it; the ref to the freed one is InvalidId.
	// Entity values taken before Save (toAlive, alive) are stale now.
	// The moved entity takes number 1 as a reuse would (D61): with a
	// generation that neither id issued before the pack has, so both stay
	// stale outside world data.
	var live []ecs.Id
	for e := range d.DemoEntity.Enum() {
		live = append(live, e.Id)
	}
	if len(live) != 1 || live[0].GetId() != 1 || live[0] == dead.Id {
		t.Fatalf("live DemoEntity ids after Save %v, want one entity packed to number 1 with a new generation (dead %v, alive %v)", live, dead.Id, alive.Id)
	}
	if _, ok := ecs.MakeRef[DemoEntity](dead.Id).Load(); ok {
		t.Fatalf("id %v of the freed entity resolves after Save", dead.Id)
	}
	if _, ok := ecs.MakeRef[DemoEntity](alive.Id).Load(); ok {
		t.Fatalf("pre-pack id %v of the moved entity resolves after Save", alive.Id)
	}
	liveRefs, liveInvalid := 0, 0
	for e := range l.Linker.Enum() {
		switch got, ok := e.Link.To.Load(); {
		case e.Link.To.Id == ecs.InvalidId:
			liveInvalid++
		case ok && got.Data.Gold == 7 && e.Link.To.Id == live[0]:
			liveRefs++
		default:
			t.Fatalf("live ref after Save = %v", e.Link.To.Id)
		}
	}
	if liveRefs != 1 || liveInvalid != 1 {
		t.Fatalf("live refs after Save: %d resolved, %d InvalidId; want 1 and 1", liveRefs, liveInvalid)
	}
	_ = toAlive

	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld, ll); err != nil {
		t.Fatalf("Load: %v", err)
	}
	var ids []ecs.Id
	for e := range ld.DemoEntity.Enum() {
		ids = append(ids, e.Id)
	}
	if len(ids) != 1 || ids[0].GetId() != 1 {
		t.Fatalf("loaded DemoEntity ids %v, want one entity packed to number 1", ids)
	}

	// Spawn into the loaded world: the freed slot must not come back.
	ld.DemoEntity.SetFreeDelay(0)
	for range 4 {
		ld.DemoEntity.Make()
	}

	resolved, invalid := 0, 0
	for e := range ll.Linker.Enum() {
		if e.Link.To.Id == ecs.InvalidId {
			invalid++
			continue
		}
		got, ok := e.Link.To.Load()
		if !ok || got.Data.Gold != 7 {
			t.Fatalf("ref to the live entity = %+v, %v; want Gold 7", got, ok)
		}
		resolved++
	}
	if resolved != 1 || invalid != 1 {
		t.Fatalf("resolved %d refs, %d InvalidId; want 1 and 1", resolved, invalid)
	}
}

// A pack (D61) keeps the blocks on their numbers, puts the ordinary
// entities on the lowest ordinary numbers in the order of their old
// numbers, and gives every live id generation 1: it keeps no generation
// history. Ids kept outside world data are not rewritten (D60).
func TestPackRenumbers(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	a := d.DemoEntity.Make()
	b := d.DemoEntity.Make()
	c := d.DemoEntity.Make()
	b.Data.Gold = 2
	c.Data.Gold = 3
	blk := d.DemoEntity.Make(3)
	blkIds := []ecs.Id{blk.Id, blk.Id.Next(), blk.Id.Next().Next()}
	for i, id := range blkIds {
		e, _ := ecs.MakeRef[DemoEntity](id).Load()
		e.Data.Gold = 10 + i
	}
	e7 := d.DemoEntity.Make()
	e8 := d.DemoEntity.Make()
	e7.Data.Gold = 7
	e8.Data.Gold = 8
	d.DemoEntity.Free(a)

	ecs.PackWorlds()

	// The numbers the world starts from may be inherited from an earlier
	// instance (D48): check them relative to the old ones.
	first := a.Id.GetId()
	inBlock := func(n uint64) bool { return n >= blk.Id.GetId() && n < blk.Id.GetId()+3 }
	var want []uint64 // the ordinary numbers b, c, e7 and e8 take
	for n := first; len(want) < 4; n++ {
		if !inBlock(n) {
			want = append(want, n)
		}
	}
	gold := map[uint64]int{}
	for e := range d.DemoEntity.Enum() {
		if e.Id.GetGeneration() != 1 {
			t.Fatalf("after pack: id %v, want generation 1", e.Id)
		}
		gold[e.Id.GetId()] = e.Data.Gold
	}
	if len(gold) != 7 || gold[want[0]] != 2 || gold[want[1]] != 3 || gold[want[2]] != 7 || gold[want[3]] != 8 {
		t.Fatalf("after pack: Gold by number %v, want 2, 3, 7, 8 at %v", gold, want)
	}
	for i, id := range blkIds {
		if gold[id.GetId()] != 10+i {
			t.Fatalf("after pack: the block moved: Gold by number %v", gold)
		}
	}

	// A second pack of a packed storage changes nothing.
	var ids []ecs.Id
	for e := range d.DemoEntity.Enum() {
		ids = append(ids, e.Id)
	}
	ecs.PackWorlds()
	i := 0
	for e := range d.DemoEntity.Enum() {
		if i >= len(ids) || e.Id != ids[i] {
			t.Fatalf("pack of a packed storage moved %v (was %v)", e.Id, ids)
		}
		i++
	}

	// New entities reuse the free numbers after the packed ones, then
	// fresh ones.
	if got := d.DemoEntity.EntitiesCount(); got != 7 {
		t.Fatalf("EntitiesCount after pack = %d, want 7", got)
	}
	for range 32 {
		d.DemoEntity.Make()
	}
	d.DemoEntity.Make(2)
	if got := d.DemoEntity.EntitiesCount(); got != 41 {
		t.Fatalf("EntitiesCount after reuse = %d, want 41", got)
	}
}

// A storage saved on its own is packed as well.
func TestStorageSavePacks(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	a := w.DemoEntity.Make()
	b := w.DemoEntity.Make()
	b.Data.Gold = 3
	w.DemoEntity.Free(a)

	var buf bytes.Buffer
	if err := w.DemoEntity.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	lw := NewDemoWorld()
	if err := lw.DemoEntity.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	n := 0
	for e := range lw.DemoEntity.Enum() {
		n++
		if e.Id.GetId() != 1 || e.Data.Gold != 3 {
			t.Fatalf("loaded %v Gold %d; want number 1, Gold 3", e.Id, e.Data.Gold)
		}
	}
	if n != 1 {
		t.Fatalf("loaded %d entities, want 1", n)
	}
}

// onLoadCalls counts MultiWorld.OnLoad calls; onLoadErr is what it returns.
var (
	onLoadCalls int
	onLoadErr   error
	onLoadLen   int
)

// OnLoad makes MultiWorld an ecs.LoadHook.
func (w *MultiWorld) OnLoad() error {
	onLoadCalls++
	onLoadLen = w.Alpha.Len()
	return onLoadErr
}

func TestLoadHook(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMultiWorld()
	w.Alpha.Make()
	w.Alpha.Make()
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data := buf.Bytes()
	w.Destroy()
	lm := NewMultiWorld()

	onLoadCalls, onLoadErr, onLoadLen = 0, nil, 0
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(data)), lm); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if onLoadCalls != 1 || onLoadLen != 2 {
		t.Fatalf("OnLoad calls %d, saw %d alphas; want 1 call after the data is loaded (2)", onLoadCalls, onLoadLen)
	}

	onLoadErr = errors.New("hook failed")
	defer func() { onLoadErr = nil }()
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(data)), lm); !errors.Is(err, onLoadErr) {
		t.Fatalf("Load error = %v, want the OnLoad error", err)
	}
}

// Save packs every world in place, the temporary ones too (D60): a world
// that is not saved keeps working refs into the packed world, and its own
// storages are packed as well.
func TestSavePacksTemporaryWorlds(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	l := NewLinkWorld()
	dead := d.DemoEntity.Make()
	alive := d.DemoEntity.Make()
	alive.Data.Gold = 9
	gap := l.Linker.Make()
	keep := l.Linker.Make()
	keep.Link.To = alive.Ref()
	keep.Link.Gens = []ecs.Ref[DemoEntity]{alive.Ref(), dead.Ref()}
	d.DemoEntity.Free(dead)
	l.Linker.Free(gap)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	n := 0
	for e := range l.Linker.Enum() {
		n++
		if e.Id.GetId() != 1 {
			t.Errorf("temporary Linker id %v, want number 1", e.Id)
		}
		got, ok := e.Link.To.Load()
		if !ok || got.Data.Gold != 9 || e.Link.To.Id.GetId() != 1 {
			t.Errorf("temporary ref after Save = %v (%v); want the live entity, number 1", e.Link.To.Id, ok)
		}
		if len(e.Link.Gens) != 2 || e.Link.Gens[0] != e.Link.To || e.Link.Gens[1].Id != ecs.InvalidId {
			t.Errorf("temporary ref slice after Save = %v", e.Link.Gens)
		}
	}
	if n != 1 {
		t.Fatalf("%d Linkers after Save, want 1", n)
	}
}

// A save is dense (D61): blocks do not move on a pack, so the live numbers
// may have holes (here a freed block before a live one), but the save
// numbers the ordinary entities 1..p and the block members after them, and
// the refs follow. Load takes only a dense save (DF6), so the round trip
// checks it.
func TestSaveIsDense(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	gone := d.DemoEntity.Make(2)
	blk := d.DemoEntity.Make(2)
	e := d.DemoEntity.Make()
	d.DemoEntity.Free(gone)
	e.Data.Gold = 1
	for i, id := range []ecs.Id{blk.Id, blk.Id.Next()} {
		m, _ := ecs.MakeRef[DemoEntity](id).Load()
		m.Data.Gold = 10 + i
	}
	l := NewLinkWorld()
	link := l.Linker.Make()
	link.Link.To = ecs.MakeRef[DemoEntity](blk.Id.Next())

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := blk.Id.GetId(); !d.DemoEntity.IsBlock(int(got)) {
		t.Fatalf("the block moved from #%d", got)
	}
	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld, ll); err != nil {
		t.Fatalf("Load: %v", err)
	}
	gold := map[uint64]int{}
	for e := range ld.DemoEntity.Enum() {
		gold[e.Id.GetId()] = e.Data.Gold
	}
	if len(gold) != 3 || gold[1] != 1 || gold[2] != 10 || gold[3] != 11 {
		t.Fatalf("loaded Gold by number %v, want 1 at #1 and the block 10, 11 at #2..3", gold)
	}
	for lk := range ll.Linker.Enum() {
		if m, ok := lk.Link.To.Load(); !ok || m.Data.Gold != 11 {
			t.Fatalf("loaded ref %v = %+v, %v; want the second block member", lk.Link.To.Id, m, ok)
		}
	}
}

// The components of a block live on a page of their own (D63): a pack moves
// the ordinary components only, the block keeps its data, and a save and
// load bring both back.
func TestBlockComponentsPackAndLoad(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	a := d.DemoEntity.Make()
	b := d.DemoEntity.Make()
	b.Data.Gold = 2
	blk := d.DemoEntity.Make(3)
	blkIds := []ecs.Id{blk.Id, blk.Id.Next(), blk.Id.Next().Next()}
	for i, id := range blkIds {
		e, _ := ecs.MakeRef[DemoEntity](id).Load()
		e.Data.Gold = 10 + i
	}
	c := d.DemoEntity.Make()
	c.Data.Gold = 3
	d.DemoEntity.Free(a)

	gold := func(w *DemoWorld) []int {
		var out []int
		for e := range w.DemoEntity.Enum() {
			out = append(out, e.Data.Gold)
		}
		return out
	}
	want := []int{2, 3, 10, 11, 12} // EntityIds: the ordinary entities, then the block
	check := func(when string, got []int) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: Gold %v, want %v", when, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: Gold %v, want %v", when, got, want)
			}
		}
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	check("after the pack", gold(d))
	if e, ok := ecs.MakeRef[DemoEntity](blk.Id).Load(); !ok || e.Data.Gold != 10 {
		t.Fatal("after the pack: the block moved or lost its data")
	}

	d.Destroy()
	ld := NewDemoWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld); err != nil {
		t.Fatalf("Load: %v", err)
	}
	check("after the load", gold(ld))

	// The block is freed as a whole and gives its page back to the next one.
	var first DemoEntity
	n := 0
	for e := range ld.DemoEntity.Enum() {
		if n == 2 {
			first = e
		}
		n++
	}
	if !ld.DemoEntity.Free(first) || ld.DemoEntity.Len() != 2 {
		t.Fatalf("Free of the loaded block: %d entities left, want 2", ld.DemoEntity.Len())
	}
	nb := ld.DemoEntity.Make(2)
	if nb.Data.Gold != 0 {
		t.Fatalf("a new block reusing the page has Gold %d, want 0", nb.Data.Gold)
	}
}
