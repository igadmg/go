package demo

import ecs "github.com/Mishka-Squat/goecs"

type DemoComponent struct {
	ecs.MetaTag `ecs:"component"`
	Gold        int
}
type DemoEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data *DemoComponent
}
type DemoQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Data *DemoComponent
}
