package demo

import (
	"testing"

	"ecs"
)

func TestUserInitCoexistsWithGenerated(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	if !initRan {
		t.Fatal("user init did not run")
	}
	if NewDemoWorld() == nil {
		t.Fatal("NewDemoWorld returned nil")
	}
}
