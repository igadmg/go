// Package bench is the gogen-ecs side of the 10k MoverUpdate comparison.
// It mirrors test/gone/testdata/ecs-demo Mover: four components, no DTO/save.
package bench

import ecs "github.com/Mishka-Squat/goecs"

type NameComponent struct {
	ecs.MetaTag `ecs:"component"`
	Value       string
}

type PosComponent struct {
	ecs.MetaTag `ecs:"component"`
	X, Y        int
}

type VelComponent struct {
	ecs.MetaTag `ecs:"component"`
	DX, DY      int
}

type TargetComponent struct {
	ecs.MetaTag `ecs:"component"`
	Id          ecs.Id
}

type Mover struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype

	Name   *NameComponent
	Pos    *PosComponent
	Vel    *VelComponent
	Target *TargetComponent
}
