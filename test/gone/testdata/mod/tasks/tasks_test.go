package tasks

import (
	"testing"

	"ecs"

	"gone.test/demo/other"
)

func TestTypeIds(t *testing.T) {
	ids := map[ecs.TypeT]string{}
	for name, ti := range map[string]ecs.HasTypeId{
		"Speed": Speed_Type, "Heat": Heat_Type, "Engine": Engine_Type,
		"other.Data": other.Data_Type, "other.Thing": other.Thing_Type,
	} {
		id := ti.TypeId()
		if id == 0 {
			t.Fatalf("%s has no id", name)
		}
		if prev, ok := ids[id]; ok {
			t.Fatalf("%s and %s share id %d", prev, name, id)
		}
		ids[id] = name
	}
	if !ecs.IsComponentType(Speed_Type.Id) || ecs.IsComponentType(Engine_Type.Id) {
		t.Errorf("component %d, entity %d", Speed_Type.Id, Engine_Type.Id)
	}
	if ecs.FindTypeIdByName(Heat_Type.Name) != Heat_Type.Id {
		t.Errorf("FindTypeIdByName(%s) = %d", Heat_Type.Name, ecs.FindTypeIdByName(Heat_Type.Name))
	}
	if ecs.PackageOf(Heat_Type.Id) != EcsPackage.Id || ecs.PackageOf(other.Data_Type.Id) != other.EcsPackage.Id {
		t.Error("PackageOf does not know the component's package")
	}
}

// A writer of a component and its reader go to different batches; a task
// that only reads another package's component joins the first batch.
func TestTaskBarriers(t *testing.T) {
	a := ecs.MakeTask(0, nil).BlockType(Speed_Type)
	b := ecs.MakeTask(0, nil).Read(Speed_Type.Id)
	c := ecs.MakeTask(0, nil).ReadType(other.Data_Type)
	q := ecs.TaskQueue{}.Schedule(a).Schedule(b).Schedule(c)
	var batches [][]ecs.TaskId
	for batch := range q.BatchTasks() {
		var ids []ecs.TaskId
		for _, task := range batch {
			ids = append(ids, task.Id())
		}
		batches = append(batches, ids)
	}
	if len(batches) != 2 || len(batches[0]) != 2 || len(batches[1]) != 1 || batches[1][0] != b.Id() {
		t.Errorf("batches %v; a=%v b=%v c=%v", batches, a.Id(), b.Id(), c.Id())
	}

	w := ecs.MakeWorld()
	defer w.Dispose()
	var order []string
	w.Schedule(ecs.MakeTask(0, func() { order = append(order, "a") }).BlockType(Speed_Type))
	w.Schedule(ecs.MakeTask(0, func() { order = append(order, "b") }).ReadType(Speed_Type))
	w.Update(0)
	if len(order) != 2 || order[0] != "a" || order[1] != "b" {
		t.Errorf("order %v, want [a b]", order)
	}
}

// D117: an entity in a barrier stands for its components, so a task that makes
// or frees entities does not run next to a query that walks them. A query
// with only optional fields walks everything.
func TestEntityBarriers(t *testing.T) {
	batches := func(a, b ecs.Task) int {
		n := 0
		for range (ecs.TaskQueue{}).Schedule(a).Schedule(b).BatchTasks() {
			n++
		}
		return n
	}
	free := ecs.MakeTask(0, nil).BlockType(Engine_Type)
	if n := batches(free, ecs.MakeTask(0, nil).Uses(heatQuery{})); n != 2 {
		t.Errorf("a task that frees engines and a query of their heat: %d batches, want 2", n)
	}
	if n := batches(free, ecs.MakeTask(0, nil).ReadType(other.Data_Type)); n != 1 {
		t.Errorf("a task that frees engines and a reader of other data: %d batches, want 1", n)
	}
	data := ecs.MakeTask(0, nil).ReadType(other.Data_Type)
	if n := batches(ecs.MakeTask(0, nil).Uses(anyQuery{}), data); n != 2 {
		t.Errorf("a query with only optional fields and any reader: %d batches, want 2", n)
	}
}
