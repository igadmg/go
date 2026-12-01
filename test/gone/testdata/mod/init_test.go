package demo

import "testing"

func TestUserInitCoexistsWithGenerated(t *testing.T) {
	if !initRan {
		t.Fatal("user init did not run")
	}
	if NewDemoWorld() == nil {
		t.Fatal("NewDemoWorld returned nil")
	}
}
